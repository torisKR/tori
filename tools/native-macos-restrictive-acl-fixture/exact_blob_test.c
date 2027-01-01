#include "exact_blob.h"
#include <stdio.h>
int main(void) {
    unsigned char expected[4] = {1,2,3,4}, changed[4] = {1,2,3,5};
    unsigned char extended[5] = {1,2,3,4,0}, big[1025] = {0};
    if (!tori_exact_acl_blob(expected,4,expected,4) ||
        tori_exact_acl_blob(expected,4,changed,4) ||
        tori_exact_acl_blob(expected,4,extended,5) ||
        tori_exact_acl_blob(expected,4,expected,3) ||
        tori_exact_acl_blob(expected,0,expected,0) ||
        tori_exact_acl_blob(big,sizeof(big),big,sizeof(big)) ||
        tori_exact_acl_blob(NULL,4,expected,4) ||
        tori_exact_acl_blob(expected,4,NULL,4))
        return 1;
    puts("Opaque ACL blob fixture: 8/8 synthetic comparisons passed");
    return 0;
}
