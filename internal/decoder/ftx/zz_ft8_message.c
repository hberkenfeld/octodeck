// Code generated for the cgo unity build. DO NOT EDIT.
// Compiles csrc/ft8/message.c (ft8_lib, MIT license, see csrc/LICENSE).
//
// stpcpy is POSIX and missing from some Windows toolchains, so a local
// version is used on every platform.
#include <string.h>
static char* ftx_stpcpy(char* dst, const char* src)
{
    size_t n = strlen(src);
    memcpy(dst, src, n + 1);
    return dst + n;
}
#define stpcpy ftx_stpcpy
#define LOG_PRINTF(...) ((void)0) // silence ft8_lib debug output
#include "csrc/ft8/message.c"
