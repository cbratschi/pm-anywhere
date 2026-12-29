//go:build darwin && arm64 && cgo

#import <Foundation/Foundation.h>
#import <Metal/Metal.h>
#include <string.h>
#include "opengl_gpu_darwin.h"

/* The GPU consumes only host-validated, clipped vertices and color state.
   Guest shaders and guest pointers are never submitted to Metal. */
static id<MTLDevice> device;
static id<MTLCommandQueue> queue;
static id<MTLRenderPipelineState> pipelines[2];
static id<MTLDepthStencilState> depthStates[8][2];
static dispatch_once_t initialized;

static void pmGLInitialize(void) {
    dispatch_once(&initialized, ^{
        @autoreleasepool {
            device = MTLCreateSystemDefaultDevice();
            if (!device) {
                return;
            }
            NSString *source =
                @"#include <metal_stdlib>\n"
                "using namespace metal;\n"
                "struct Vertex { float4 position; float4 color; };\n"
                "struct Varying { float4 position [[position]]; float4 color; float pointSize [[point_size]]; };\n"
                "vertex Varying pmVertex(const device Vertex *vertices [[buffer(0)]], uint index [[vertex_id]]) {\n"
                "    Varying out; out.position=vertices[index].position; out.color=vertices[index].color; out.pointSize=1.0; return out;\n"
                "}\n"
                "fragment float4 pmFragment(Varying in [[stage_in]]) { return in.color; }\n";
            NSError *error = nil;
            id<MTLLibrary> library = [device newLibraryWithSource:source options:nil error:&error];
            if (!library) {
                return;
            }
            MTLRenderPipelineDescriptor *descriptor = [[MTLRenderPipelineDescriptor alloc] init];
            descriptor.vertexFunction = [library newFunctionWithName:@"pmVertex"];
            descriptor.fragmentFunction = [library newFunctionWithName:@"pmFragment"];
            descriptor.colorAttachments[0].pixelFormat = MTLPixelFormatRGBA8Unorm;
            descriptor.depthAttachmentPixelFormat = MTLPixelFormatDepth32Float;
            pipelines[0] = [device newRenderPipelineStateWithDescriptor:descriptor error:&error];
            MTLRenderPipelineColorAttachmentDescriptor *attachment = descriptor.colorAttachments[0];
            attachment.blendingEnabled = YES;
            attachment.sourceRGBBlendFactor = MTLBlendFactorSourceAlpha;
            attachment.destinationRGBBlendFactor = MTLBlendFactorOneMinusSourceAlpha;
            attachment.sourceAlphaBlendFactor = MTLBlendFactorSourceAlpha;
            attachment.destinationAlphaBlendFactor = MTLBlendFactorOneMinusSourceAlpha;
            pipelines[1] = [device newRenderPipelineStateWithDescriptor:descriptor error:&error];
            [descriptor.vertexFunction release];
            [descriptor.fragmentFunction release];
            [descriptor release];
            [library release];
            if (!pipelines[0] || !pipelines[1]) {
                return;
            }
            queue = [device newCommandQueue];
            for (NSUInteger compare = 0; compare < 8; compare++) {
                for (NSUInteger write = 0; write < 2; write++) {
                    MTLDepthStencilDescriptor *state = [[MTLDepthStencilDescriptor alloc] init];
                    state.depthCompareFunction = (MTLCompareFunction)compare;
                    state.depthWriteEnabled = write != 0;
                    depthStates[compare][write] = [device newDepthStencilStateWithDescriptor:state];
                    [state release];
                }
            }
        }
    });
}

int pmGLMetalAvailable(void) {
    pmGLInitialize();
    return device && queue && pipelines[0] && pipelines[1];
}

/* A single submission renders the complete opaque batch into offscreen GPU
   textures. Read back color and depth only after successful completion,
   keeping the previous CPU buffers unchanged on any command failure. */
int pmGLMetalDraw(int width, int height, const uint8_t *clearColor, double clearDepth,
    const PMGLVertex *vertices, unsigned vertexCount, const PMGLBatch *batches,
    unsigned batchCount, uint8_t *rgba, float *depth) {
    @autoreleasepool {
        enum { rowAlignment = 256, channels = 4, opaque = 255 };
        if (!pmGLMetalAvailable() || width <= 0 || height <= 0 || !vertexCount || !batchCount) {
            return 0;
        }

        // Autoreleased allocations belong to this bounded draw call.
        MTLTextureDescriptor *colorDesc = [MTLTextureDescriptor
            texture2DDescriptorWithPixelFormat:MTLPixelFormatRGBA8Unorm width:width height:height mipmapped:NO];
        colorDesc.usage = MTLTextureUsageRenderTarget;
        colorDesc.storageMode = MTLStorageModePrivate;
        id<MTLTexture> color = [[device newTextureWithDescriptor:colorDesc] autorelease];

        MTLTextureDescriptor *depthDesc = [MTLTextureDescriptor
            texture2DDescriptorWithPixelFormat:MTLPixelFormatDepth32Float width:width height:height mipmapped:NO];
        depthDesc.usage = MTLTextureUsageRenderTarget;
        depthDesc.storageMode = MTLStorageModePrivate;
        id<MTLTexture> depthTexture = [[device newTextureWithDescriptor:depthDesc] autorelease];

        const NSUInteger row = (NSUInteger)width * channels;
        const NSUInteger stride = (row + rowAlignment - 1) & ~(rowAlignment - 1);
        const NSUInteger bytes = stride * height;
        id<MTLBuffer> colorBuffer = [[device newBufferWithLength:bytes options:MTLResourceStorageModeShared] autorelease];
        id<MTLBuffer> depthBuffer = [[device newBufferWithLength:bytes options:MTLResourceStorageModeShared] autorelease];
        id<MTLBuffer> vertexBuffer = [[device newBufferWithBytes:vertices length:(NSUInteger)vertexCount * sizeof(PMGLVertex)
            options:MTLResourceStorageModeShared] autorelease];

        if (!color || !depthTexture || !colorBuffer || !depthBuffer || !vertexBuffer) {
            return 0;
        }

        MTLRenderPassDescriptor *pass = [MTLRenderPassDescriptor renderPassDescriptor];
        pass.colorAttachments[0].texture = color;
        pass.colorAttachments[0].loadAction = MTLLoadActionClear;
        pass.colorAttachments[0].storeAction = MTLStoreActionStore;
        pass.colorAttachments[0].clearColor = MTLClearColorMake(
            (double)clearColor[0]/opaque, (double)clearColor[1]/opaque,
            (double)clearColor[2]/opaque, (double)clearColor[3]/opaque);
        pass.depthAttachment.texture = depthTexture;
        pass.depthAttachment.loadAction = MTLLoadActionClear;
        pass.depthAttachment.storeAction = MTLStoreActionStore;
        pass.depthAttachment.clearDepth = clearDepth;

        id<MTLCommandBuffer> command = [queue commandBuffer];
        id<MTLRenderCommandEncoder> encoder = [command renderCommandEncoderWithDescriptor:pass];
        if (!command || !encoder) {
            return 0;
        }
        [encoder setVertexBuffer:vertexBuffer offset:0 atIndex:0];
        for (unsigned i = 0; i < batchCount; i++) {
            PMGLBatch batch = batches[i];
            MTLPrimitiveType primitive;
            switch (batch.primitive) {
                case 0: primitive = MTLPrimitiveTypePoint; break;
                case 1: primitive = MTLPrimitiveTypeLine; break;
                case 2: primitive = MTLPrimitiveTypeTriangle; break;
                default: [encoder endEncoding]; return 0;
            }
            if (batch.compare >= 8 || batch.write >= 2 || batch.blend >= 2 ||
                batch.first > vertexCount || batch.count > vertexCount - batch.first ||
                !depthStates[batch.compare][batch.write]) {
                [encoder endEncoding];
                return 0;
            }
            [encoder setRenderPipelineState:pipelines[batch.blend]];
            [encoder setDepthStencilState:depthStates[batch.compare][batch.write]];
            [encoder drawPrimitives:primitive vertexStart:batch.first vertexCount:batch.count];
        }
        [encoder endEncoding];

        id<MTLBlitCommandEncoder> blit = [command blitCommandEncoder];
        if (!blit) {
            return 0;
        }
        const MTLOrigin origin = MTLOriginMake(0,0,0);
        const MTLSize size = MTLSizeMake(width,height,1);
        [blit copyFromTexture:color sourceSlice:0 sourceLevel:0 sourceOrigin:origin sourceSize:size
            toBuffer:colorBuffer destinationOffset:0 destinationBytesPerRow:stride destinationBytesPerImage:bytes];
        [blit copyFromTexture:depthTexture sourceSlice:0 sourceLevel:0 sourceOrigin:origin sourceSize:size
            toBuffer:depthBuffer destinationOffset:0 destinationBytesPerRow:stride destinationBytesPerImage:bytes];
        [blit endEncoding];
        [command commit];
        [command waitUntilCompleted];

        if (command.status != MTLCommandBufferStatusCompleted) {
            return 0;
        }

        const uint8_t *pixels = colorBuffer.contents;
        const uint8_t *depthPixels = depthBuffer.contents;
        for (int y = 0; y < height; y++) {
            memcpy(rgba + y * row, pixels + y * stride, row);
            memcpy((uint8_t *)depth + y * row, depthPixels + y * stride, row);
        }
        return 1;
    }
}
