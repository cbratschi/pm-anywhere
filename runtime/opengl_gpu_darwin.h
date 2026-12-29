#ifndef PMANYWHERE_GL_METAL_H
#define PMANYWHERE_GL_METAL_H
#include <stdint.h>

typedef struct PMGLVertex {
    float position[4];
    float color[4];
} PMGLVertex;

typedef struct PMGLBatch {
    uint32_t first, count, primitive, compare, write, blend;
} PMGLBatch;

int pmGLMetalAvailable(void);
int pmGLMetalDraw(int width, int height, const uint8_t *clearColor, double clearDepth,
    const PMGLVertex *vertices, unsigned vertexCount, const PMGLBatch *batches,
    unsigned batchCount, uint8_t *rgba, float *depth);
#endif
