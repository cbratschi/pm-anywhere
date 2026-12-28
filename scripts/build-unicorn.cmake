# Build the native x86 guest CPU from the same source on every host.
# Run with cmake -DPM_TARGET=<os>-<arch> -P scripts/build-unicorn.cmake.
cmake_minimum_required(VERSION 3.21)

get_filename_component(root "${CMAKE_CURRENT_LIST_DIR}/.." ABSOLUTE)
set(vendor "${root}/third_party/unicorn")
file(READ "${vendor}/native.json" inputs)

foreach(key IN ITEMS version url sha256)
    string(JSON ${key} GET "${inputs}" ${key})
endforeach()

set(patch "${vendor}/${version}-native.patch")
file(SHA256 "${patch}" patch_hash)
file(SHA256 "${CMAKE_CURRENT_LIST_FILE}" recipe_hash)

if(PM_TARGET STREQUAL "windows-amd64" AND CMAKE_HOST_WIN32)
    set(library unicorn.dll)
    set(config Release/)
    # Keep the Win64 setjmp and longjmp implementations in the x64 DLL.
    # The ARM64X system runtime can fail to unwind translated guest code.
    set(platform -A x64 -DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded)
    set(default_output "${root}/release")
    file(TO_CMAKE_PATH "$ENV{TEMP}" temp)
elseif(PM_TARGET MATCHES "^(darwin|linux)-(amd64|arm64)$" AND CMAKE_HOST_UNIX)
    set(default_output "${root}/release/hosts/${PM_TARGET}")
    set(temp /tmp)

    if(PM_TARGET MATCHES "^darwin-" AND CMAKE_HOST_APPLE)
        set(library libunicorn.2.dylib)
    elseif(PM_TARGET MATCHES "^linux-" AND CMAKE_HOST_SYSTEM_NAME STREQUAL "Linux")
        set(library libunicorn.so.2)
    else()
        message(FATAL_ERROR "Build ${PM_TARGET} on the matching operating system")
    endif()
else()
    message(FATAL_ERROR "Specify a supported PM_TARGET for this build host")
endif()

if(NOT PM_OUTPUT)
    set(PM_OUTPUT "${default_output}")
endif()

if(NOT PM_SOURCE_ZIP)
    set(PM_SOURCE_ZIP "${root}/release/sources/unicorn-${version}.zip")

    if(NOT EXISTS "${PM_SOURCE_ZIP}")
        file(MAKE_DIRECTORY "${root}/release/sources")
        file(DOWNLOAD "${url}" "${PM_SOURCE_ZIP}.part"
            TLS_VERIFY ON EXPECTED_HASH "SHA256=${sha256}")
        file(RENAME "${PM_SOURCE_ZIP}.part" "${PM_SOURCE_ZIP}")
    endif()
endif()

file(SHA256 "${PM_SOURCE_ZIP}" archive_hash)

if(NOT archive_hash STREQUAL sha256)
    message(FATAL_ERROR "Unexpected Unicorn ${version} archive checksum")
endif()

find_program(git git REQUIRED)
# Use 64 random bits to keep concurrent builds in separate directories.
set(nonce_digits 16)
string(RANDOM LENGTH ${nonce_digits} ALPHABET 0123456789abcdef nonce)
set(work "${temp}/pm-unicorn-${nonce}")
set(source "${work}/unicorn-${version}")
set(build "${work}/build")

if(NOT IS_ABSOLUTE "${temp}" OR EXISTS "${work}" OR IS_SYMLINK "${work}")
    message(FATAL_ERROR "Cannot create a private Unicorn build directory")
endif()

file(MAKE_DIRECTORY "${work}")
file(ARCHIVE_EXTRACT INPUT "${PM_SOURCE_ZIP}" DESTINATION "${work}")
execute_process(
    COMMAND "${CMAKE_COMMAND}" -E env "GIT_CEILING_DIRECTORIES=${work}"
            "${git}" -c core.autocrlf=false apply "${patch}"
    WORKING_DIRECTORY "${source}"
    COMMAND_ERROR_IS_FATAL ANY
)

if(CMAKE_HOST_WIN32)
    # MSVC expands __FILE__ in Unicorn's assertions even in release builds.
    # Preserve source-relative filenames and line numbers in the temporary tree.
    file(GLOB_RECURSE units RELATIVE "${source}" "${source}/*.c" "${source}/*.h")

    foreach(unit IN LISTS units)
        file(READ "${source}/${unit}" contents)
        file(WRITE "${source}/${unit}" "#line 1 \"${unit}\"\n${contents}")
    endforeach()
else()
    set(compile_flags "-ffile-prefix-map=${work}=.")

    if(CMAKE_HOST_APPLE)
        # Both QEMU and Unicorn probe the compiler outside CMake. Pass the
        # selected architecture to those probes too, including on Apple Silicon.
        if(PM_TARGET STREQUAL "darwin-amd64")
            set(cpu x86_64)

            # Unicorn 2.1.4 selects MAP_JIT automatically only on Apple Arm.
            # Signed Intel hosts also need it for the translation buffer
            # when the hardened runtime permits JIT execution.
            string(APPEND compile_flags " -DUSE_MAP_JIT")
        else()
            set(cpu arm64)
        endif()

        set(ENV{ARCHFLAGS} "-arch ${cpu}")
        file(WRITE "${work}/cc" "#!/bin/sh\nexec /usr/bin/clang -arch ${cpu} \"$@\"\n")
        file(CHMOD "${work}/cc" PERMISSIONS OWNER_READ OWNER_WRITE OWNER_EXECUTE)
        list(APPEND platform "-DCMAKE_C_COMPILER=${work}/cc" "-DCMAKE_OSX_ARCHITECTURES=${cpu}")
    endif()

    list(APPEND platform "-DCMAKE_C_FLAGS=${compile_flags}")
endif()

execute_process(
    COMMAND "${CMAKE_COMMAND}" -S "${source}" -B "${build}" ${platform}
            -DCMAKE_BUILD_TYPE=Release -DCMAKE_POLICY_VERSION_MINIMUM=3.5
            -DUNICORN_ARCH=x86 -DUNICORN_X86_BLOCK_COUNT=ON
            -DUNICORN_LEGACY_STATIC_ARCHIVE=OFF -DUNICORN_BUILD_TESTS=OFF
            -DBUILD_SHARED_LIBS=ON
    COMMAND_ERROR_IS_FATAL ANY
)
# Bound simultaneous C compiler processes on low-memory builders.
set(compile_jobs 4)
execute_process(
    COMMAND "${CMAKE_COMMAND}" --build "${build}" --config Release --target unicorn --parallel ${compile_jobs}
    COMMAND_ERROR_IS_FATAL ANY
)

# Resolve versioned symlinks before uploading individual workflow artifacts.
file(REAL_PATH "${build}/${config}${library}" binary)
file(SHA256 "${binary}" binary_hash)
file(MAKE_DIRECTORY "${PM_OUTPUT}")
file(COPY_FILE "${binary}" "${PM_OUTPUT}/${library}" ONLY_IF_DIFFERENT)
file(WRITE "${PM_OUTPUT}/unicorn-build.json"
    "{\n"
    "    \"target\": \"${PM_TARGET}\",\n"
    "    \"library\": \"${library}\",\n"
    "    \"version\": \"${version}\",\n"
    "    \"source_sha256\": \"${archive_hash}\",\n"
    "    \"patch_sha256\": \"${patch_hash}\",\n"
    "    \"recipe_sha256\": \"${recipe_hash}\",\n"
    "    \"library_sha256\": \"${binary_hash}\"\n"
    "}\n"
)

file(REMOVE_RECURSE "${work}")
message(STATUS "Built ${library} for ${PM_TARGET} (${binary_hash})")
