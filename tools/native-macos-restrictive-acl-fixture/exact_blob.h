#ifndef TORI_EXACT_FIXTURE_ACL_BLOB_H
#define TORI_EXACT_FIXTURE_ACL_BLOB_H
#include <stddef.h>
#include <string.h>
/* Compare opaque public acl_copy_ext_native output, not private struct layout.
 * No null, empty, truncated, oversized or prefix-only evidence is accepted. */
#define TORI_ACL_FIXTURE_BLOB_MAX 1024U
static inline int tori_exact_acl_blob(const void *expected, size_t expected_size,
                                      const void *actual, size_t actual_size) {
    return expected && actual && expected_size > 0 &&
           expected_size <= TORI_ACL_FIXTURE_BLOB_MAX &&
           actual_size == expected_size &&
           memcmp(expected, actual, expected_size) == 0;
}
#endif
