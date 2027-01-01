/* Test-only, no app/installer/bootstrap/release authority.
 * Public Darwin ACL APIs only on a freshly created, nonce-named runner temp
 * directory and two dummy files. No protected xattr, ACL edits of existing
 * objects, user profile/DB, elevated process, or fallback. */
#if !defined(__APPLE__) || !defined(__arm64__)
#error This fixture requires an actual Mac ARM64 SDK and host
#endif

#include <sys/types.h>
#include <sys/file.h>
#include <sys/acl.h>
#include <sys/stat.h>
#include <sys/mount.h>
#include <sys/xattr.h>
#include <fcntl.h>
#include <membership.h>
#include <uuid/uuid.h>
#include <errno.h>
#include <limits.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include "exact_blob.h"

static const char fixture_temp[] = "/Users/runner/work/_temp";
static const char scratch_prefix[] = "tori-mac-acl-fixture-";
static const char control_name[] = "control.txt";
static const char restricted_name[] = "restricted.txt";
static const char marker_name[] = "com.toriskr.tori.fixture-marker";
static const char data[] = "independently owned synthetic bytes";
static const unsigned char marker = 0x41;

static int env_is(const char *key, const char *value) {
    const char *v = getenv(key);
    return v && !strcmp(v,value);
}
static int same_object(const struct stat *a,const struct stat *b) {
    return a->st_dev == b->st_dev && a->st_ino == b->st_ino &&
           a->st_uid == b->st_uid && a->st_mode == b->st_mode &&
           a->st_nlink == b->st_nlink;
}
static int local_apfs(int fd) {
    struct statfs s;
    return fstatfs(fd,&s)==0 && !strcmp(s.f_fstypename,"apfs") &&
           (s.f_flags & MNT_LOCAL)!=0 && (s.f_flags & MNT_RDONLY)==0;
}
static int private_object(int fd, int parent, const char *leaf, int directory,
                          dev_t expected_device, uid_t expected_uid, struct stat *out) {
    struct stat held,named;
    if(fstat(fd,&held)!=0 || fstatat(parent,leaf,&named,AT_SYMLINK_NOFOLLOW)!=0 ||
       !same_object(&held,&named) || held.st_uid!=expected_uid ||
       held.st_dev!=expected_device || (held.st_mode&07777)!=(directory?0700:0600) ||
       (directory?!S_ISDIR(held.st_mode):(!S_ISREG(held.st_mode)||held.st_nlink!=1)) ||
       !local_apfs(fd)) return 0;
    if(out) *out=held;
    return 1;
}

/* Construct exactly ONE deny ACE, local owner's UUID, no entry inheritance.
 * This grants no rights (unresolved rights retain the BSD mode policy).
 * ACL_FLAG_NO_INHERIT is supplied at object creation to refuse parent ACEs.
 * It may be consumed by the kernel; either exact known serialized flag
 * variant is acceptable ONLY if every other ACL byte still matches. */
static acl_t build_acl(const uuid_t owner, int deny_xattr, int creation_flag) {
    acl_t acl=acl_init(1);
    acl_entry_t entry;
    acl_permset_t perm;
    acl_flagset_t flags;
    if(!acl) return NULL;
    if(acl_get_flagset_np(acl,&flags)!=0 || acl_clear_flags_np(flags)!=0 ||
       (creation_flag && acl_add_flag_np(flags,ACL_FLAG_NO_INHERIT)!=0) ||
       acl_set_flagset_np(acl,flags)!=0 ||
       acl_create_entry(&acl,&entry)!=0 ||
       acl_set_tag_type(entry,ACL_EXTENDED_DENY)!=0 ||
       acl_set_qualifier(entry,owner)!=0 ||
       acl_get_flagset_np(entry,&flags)!=0 || acl_clear_flags_np(flags)!=0 ||
       acl_set_flagset_np(entry,flags)!=0 ||
       acl_get_permset(entry,&perm)!=0 || acl_clear_perms(perm)!=0 ||
       acl_add_perm(perm,ACL_CHANGE_OWNER)!=0 ||
       (deny_xattr && acl_add_perm(perm,ACL_WRITE_EXTATTRIBUTES)!=0) ||
       acl_set_permset(entry,perm)!=0 || acl_valid(acl)!=0) {
        acl_free(acl);return NULL;
    }
    return acl;
}
typedef struct { _Alignas(uint64_t) unsigned char bytes[TORI_ACL_FIXTURE_BLOB_MAX]; size_t size; } acl_blob;
static int form_blob(acl_t acl,acl_blob *out) {
    if(!acl || !out || acl_valid(acl)!=0) return 0;
    ssize_t n=acl_size(acl);
    if(n<=0 || (size_t)n>sizeof(out->bytes)) return 0;
    memset(out,0,sizeof(*out));
    if(acl_copy_ext_native(out->bytes,acl,n)!=n) return 0;
    out->size=(size_t)n;
    return 1;
}
static int same_blob(const acl_blob *a,const acl_blob *b) {
    return tori_exact_acl_blob(a->bytes,a->size,b->bytes,b->size);
}
// Structured validation of the explicit ACE in addition to the full
// canonical opaque representation check. Exact representation size/bytes,
// not an ambiguous "no more entries" error, binds the total entry set.
static int exact_deny_entry(acl_t acl,const uuid_t owner,int deny_xattr) {
    acl_entry_t entry;
    acl_tag_t tag;
    acl_permset_mask_t mask;
    acl_flagset_t flags;
    if(!acl||acl_get_entry(acl,ACL_FIRST_ENTRY,&entry)!=0||
       acl_get_tag_type(entry,&tag)!=0||tag!=ACL_EXTENDED_DENY||
       acl_get_permset_mask_np(entry,&mask)!=0||
       mask!=(acl_permset_mask_t)(ACL_CHANGE_OWNER | (deny_xattr?ACL_WRITE_EXTATTRIBUTES:0))||
       acl_get_flagset_np(entry,&flags)!=0) return 0;
    const acl_flag_t entry_flags[]={ACL_ENTRY_INHERITED,ACL_ENTRY_FILE_INHERIT,
        ACL_ENTRY_DIRECTORY_INHERIT,ACL_ENTRY_LIMIT_INHERIT,ACL_ENTRY_ONLY_INHERIT};
    for(size_t i=0;i<sizeof(entry_flags)/sizeof(entry_flags[0]);i++)
        if(acl_get_flag_np(flags,entry_flags[i])!=0) return 0;
    void *qualifier=acl_get_qualifier(entry);
    if(!qualifier) return 0;
    int ok=memcmp(qualifier,owner,sizeof(uuid_t))==0;
    if(acl_free(qualifier)!=0) return 0;
    return ok;
}
static int observe_acl(int fd,const uuid_t owner,int deny_xattr,
                       const acl_blob *without_create_flag,const acl_blob *with_create_flag,
                       const acl_blob *different0,const acl_blob *different1) {
    // NULL/error always denies; no ENOENT or omitted attribute interpretation.
    acl_t acl=acl_get_fd_np(fd,ACL_TYPE_EXTENDED);
    if(!acl) return 0;
    acl_blob actual;
    int ok=exact_deny_entry(acl,owner,deny_xattr) && form_blob(acl,&actual) &&
           (same_blob(without_create_flag,&actual)||same_blob(with_create_flag,&actual)) &&
           !same_blob(different0,&actual) && !same_blob(different1,&actual);
    if(acl_free(acl)!=0) return 0;
    return ok;
}
static filesec_t creation_security(acl_t acl,mode_t mode) {
    filesec_t sec=filesec_init();
    if(!sec) return NULL;
    // FILESEC_ACL takes pointer to acl_t; copy performed by public libc.
    if(filesec_set_property(sec,FILESEC_MODE,&mode)!=0 ||
       filesec_set_property(sec,FILESEC_ACL,&acl)!=0) {
        filesec_free(sec);return NULL;
    }
    return sec;
}
static int verify_data(int fd) {
    char got[sizeof(data)];
    if(pwrite(fd,data,sizeof(data),0)!=(ssize_t)sizeof(data) ||
       pread(fd,got,sizeof(got),0)!=(ssize_t)sizeof(got) ||
       memcmp(data,got,sizeof(data))!=0) return 0;
    struct stat s;
    return fstat(fd,&s)==0 && s.st_size==(off_t)sizeof(data);
}
/* Read-only checks on independently reopened fixture descriptors. Neither an
 * advisory lock nor these observed identities confers bootstrap authority. */
static int same_reopen_snapshot(const struct stat *a,const struct stat *b) {
    return same_object(a,b) && a->st_gid==b->st_gid &&
           a->st_size==b->st_size && a->st_flags==b->st_flags &&
           a->st_mtimespec.tv_sec==b->st_mtimespec.tv_sec &&
           a->st_mtimespec.tv_nsec==b->st_mtimespec.tv_nsec &&
           a->st_ctimespec.tv_sec==b->st_ctimespec.tv_sec &&
           a->st_ctimespec.tv_nsec==b->st_ctimespec.tv_nsec;
}
static int read_existing_data(int fd) {
    char got[sizeof(data)];
    struct stat s;
    return fstat(fd,&s)==0 && s.st_size==(off_t)sizeof(data) &&
           pread(fd,got,sizeof(got),0)==(ssize_t)sizeof(got) &&
           memcmp(data,got,sizeof(data))==0;
}
static int reopened_pair(int original,int reopened,int parent,const char *leaf,
                         int directory,dev_t device,uid_t uid,const uuid_t owner,
                         int deny_xattr,const acl_blob *expected0,const acl_blob *expected1,
                         const acl_blob *different0,const acl_blob *different1) {
    struct stat a,b;
    return private_object(original,parent,leaf,directory,device,uid,&a) &&
           private_object(reopened,parent,leaf,directory,device,uid,&b) &&
           same_reopen_snapshot(&a,&b) &&
           observe_acl(original,owner,deny_xattr,expected0,expected1,different0,different1) &&
           observe_acl(reopened,owner,deny_xattr,expected0,expected1,different0,different1) &&
           (directory || (read_existing_data(original) && read_existing_data(reopened)));
}
static int reopened_markers(int control,int restricted) {
    unsigned char got=0;
    if(fgetxattr(control,marker_name,&got,1,0,0)!=1||got!=marker) return 0;
    errno=0;
    return fgetxattr(restricted,marker_name,&got,1,0,0)==-1&&errno==ENOATTR;
}
static int observe_reopen_lease(int base,int root,int control,int restricted,
                                const char *leaf,dev_t device,uid_t uid,const uuid_t owner,
                                const acl_blob *d0,const acl_blob *d1,
                                const acl_blob *c0,const acl_blob *c1,const char **phase) {
    int holder=-1,contender=-1,recontrol=-1,rerestricted=-1,ok=0;
    const int dir_flags=O_RDONLY|O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC|O_NONBLOCK;
    const int file_flags=O_RDONLY|O_NOFOLLOW|O_CLOEXEC|O_NONBLOCK;
    struct stat root_before,control_before,restricted_before,after;
    *phase="fixture-prelock-snapshot";
    if(!private_object(root,base,leaf,1,device,uid,&root_before)||
       !private_object(control,root,control_name,0,device,uid,&control_before)||
       !private_object(restricted,root,restricted_name,0,device,uid,&restricted_before)) goto done;
    *phase="reopen-exact-root";
    // Separate openat calls, not dup/fork-inherited file descriptions.
    holder=openat(base,leaf,dir_flags);
    contender=openat(base,leaf,dir_flags);
    if(holder<0||contender<0||holder==contender||holder==root||contender==root||
       !reopened_pair(root,holder,base,leaf,1,device,uid,owner,1,d0,d1,c0,c1)||
       !reopened_pair(root,contender,base,leaf,1,device,uid,owner,1,d0,d1,c0,c1)) goto done;
    *phase="reopen-exact-regular-files";
    recontrol=openat(contender,control_name,file_flags);
    rerestricted=openat(contender,restricted_name,file_flags);
    if(recontrol<0||rerestricted<0||
       !reopened_pair(control,recontrol,contender,control_name,0,device,uid,owner,0,c0,c1,d0,d1)||
       !reopened_pair(restricted,rerestricted,contender,restricted_name,0,device,uid,owner,1,d0,d1,c0,c1)||
       !reopened_markers(recontrol,rerestricted)) goto done;
    *phase="independent-holder-exclusive-lock";
    if(flock(holder,LOCK_EX|LOCK_NB)!=0) goto done;
    *phase="independent-contender-lock-refusal";
    errno=0;
    if(flock(contender,LOCK_EX|LOCK_NB)==0||
       (errno!=EWOULDBLOCK&&errno!=EAGAIN)) goto done;
    *phase="close-exclusive-holder";
    // Close rather than LOCK_UN to observe the actual lock lifetime.
    int close_result=close(holder);
    holder=-1; // no retry on an uncertain descriptor after close error
    if(close_result!=0) goto done;
    *phase="independent-reacquire-after-close";
    if(flock(contender,LOCK_EX|LOCK_NB)!=0) goto done;
    *phase="reopened-locked-object-recheck";
    if(!reopened_pair(root,contender,base,leaf,1,device,uid,owner,1,d0,d1,c0,c1)||
       !reopened_pair(control,recontrol,contender,control_name,0,device,uid,owner,0,c0,c1,d0,d1)||
       !reopened_pair(restricted,rerestricted,contender,restricted_name,0,device,uid,owner,1,d0,d1,c0,c1)||
       !reopened_markers(recontrol,rerestricted)) goto done;
    *phase="fixture-postlock-snapshot";
    if(fstat(root,&after)!=0||!same_reopen_snapshot(&root_before,&after)||
       fstat(control,&after)!=0||!same_reopen_snapshot(&control_before,&after)||
       fstat(restricted,&after)!=0||!same_reopen_snapshot(&restricted_before,&after)) goto done;
    ok=1;
done:
    if(ok) *phase="reopened-descriptor-cleanup";
    if(rerestricted>=0&&close(rerestricted)!=0) ok=0;
    if(recontrol>=0&&close(recontrol)!=0) ok=0;
    if(contender>=0&&close(contender)!=0) ok=0;
    if(holder>=0&&close(holder)!=0) ok=0;
    return ok;
}
static int remove_owned(int parent,const char *leaf,int held,int is_dir,
                        uid_t uid,dev_t dev) {
    struct stat named;
    if(!private_object(held,parent,leaf,is_dir,dev,uid,&named)) return 0;
    return unlinkat(parent,leaf,is_dir?AT_REMOVEDIR:0)==0;
}
static int make_leaf(char *out,size_t cap) {
    unsigned char nonce[16];
    static const char hex[]="0123456789abcdef";
    arc4random_buf(nonce,sizeof(nonce));
    size_t n=strlen(scratch_prefix);
    if(cap<n+2*sizeof(nonce)+1) return 0;
    memcpy(out,scratch_prefix,n);
    for(size_t i=0;i<sizeof(nonce);i++) {
        out[n+2*i]=hex[nonce[i]>>4];
        out[n+2*i+1]=hex[nonce[i]&15];
    }
    out[n+2*sizeof(nonce)]='\0';return 1;
}
int main(void) {
    const char *phase="host-context";
    uid_t uid=geteuid();
    int base=-1,root=-1,control=-1,restricted=-1;
    int root_created=0,ok=0;
    dev_t device=0;
    char leaf[80],canonical[PATH_MAX];
    acl_t deny_base=NULL,deny_create=NULL,control_base=NULL,control_create=NULL;
    filesec_t dir_sec=NULL,file_sec=NULL,control_sec=NULL;
    acl_blob d0,d1,c0,c1;
    struct stat base_st,named,root_identity,after;
    uuid_t owner_uuid;
    uid_t reverse_uid=0;
    int reverse_type=-1;

    // Exact observed standard hosted runner scratch, not a configurable user
    // install/home path. No build or fixture invocation is privileged.
    if(!env_is("GITHUB_ACTIONS","true")||!env_is("GITHUB_REPOSITORY","torisKR/tori")||
       !env_is("GITHUB_REPOSITORY_ID","1518362903")||!env_is("RUNNER_OS","macOS")||
       !env_is("RUNNER_ARCH","ARM64")||!env_is("RUNNER_TEMP",fixture_temp)||
       !env_is("TORI_MAC_ACL_FIXTURE",fixture_temp)||!uid||getuid()!=uid||
       getgid()!=getegid()) goto done;
    phase="canonical-runner-temp";
    if(!realpath(fixture_temp,canonical)||strcmp(canonical,fixture_temp)!=0||
       lstat(fixture_temp,&named)!=0||!S_ISDIR(named.st_mode)) goto done;
    base=open(fixture_temp,O_RDONLY|O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC);
    if(base<0||fstat(base,&base_st)!=0||!same_object(&named,&base_st)||
       base_st.st_uid!=uid||(base_st.st_mode&0022)!=0||!local_apfs(base)) goto done;
    device=base_st.st_dev;
    umask(077);
    phase="owner-uuid";
    if(mbr_uid_to_uuid(uid,owner_uuid)!=0||uuid_is_null(owner_uuid)||
       mbr_uuid_to_id(owner_uuid,&reverse_uid,&reverse_type)!=0||
       reverse_uid!=uid||reverse_type!=ID_TYPE_UID) goto done;
    phase="exact-restrictive-policy";
    deny_base=build_acl(owner_uuid,1,0);deny_create=build_acl(owner_uuid,1,1);
    control_base=build_acl(owner_uuid,0,0);control_create=build_acl(owner_uuid,0,1);
    if(!exact_deny_entry(deny_base,owner_uuid,1)||!exact_deny_entry(deny_create,owner_uuid,1)||
       !exact_deny_entry(control_base,owner_uuid,0)||!exact_deny_entry(control_create,owner_uuid,0)||
       !form_blob(deny_base,&d0)||!form_blob(deny_create,&d1)||
       !form_blob(control_base,&c0)||!form_blob(control_create,&c1)||
       same_blob(&d0,&c0)||same_blob(&d0,&c1)||
       same_blob(&d1,&c0)||same_blob(&d1,&c1)) goto done;
    phase="atomic-creation-security";
    dir_sec=creation_security(deny_create,0700);
    file_sec=creation_security(deny_create,0600);
    control_sec=creation_security(control_create,0600);
    if(!dir_sec||!file_sec||!control_sec||!make_leaf(leaf,sizeof(leaf))) goto done;
    // Only this single-threaded disposable process changes cwd, to the
    // already-held runner-temp descriptor. mkdirx_np/openx_np then use
    // one generated name, never an ambient path or existing object.
    phase="new-private-root";
    if(fchdir(base)!=0||mkdirx_np(leaf,dir_sec)!=0) goto done;
    root_created=1;
    root=openat(base,leaf,O_RDONLY|O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC);
    if(root<0||!private_object(root,base,leaf,1,device,uid,&root_identity)||
       !observe_acl(root,owner_uuid,1,&d0,&d1,&c0,&c1)||fchdir(root)!=0) goto done;
    phase="new-control-file";
    control=openx_np(control_name,O_CREAT|O_EXCL|O_RDWR|O_NOFOLLOW|O_CLOEXEC,control_sec);
    if(control<0||!private_object(control,root,control_name,0,device,uid,NULL)||
       !observe_acl(control,owner_uuid,0,&c0,&c1,&d0,&d1)||!verify_data(control)) goto done;
    phase="new-restricted-file";
    restricted=openx_np(restricted_name,O_CREAT|O_EXCL|O_RDWR|O_NOFOLLOW|O_CLOEXEC,file_sec);
    if(restricted<0||!private_object(restricted,root,restricted_name,0,device,uid,NULL)||
       !observe_acl(restricted,owner_uuid,1,&d0,&d1,&c0,&c1)||
       !verify_data(restricted)) goto done;
    phase="ordinary-control-xattr";
    // Not com.apple.system.*. Only one byte on the newly created dummy file.
    unsigned char got=0;
    if(fsetxattr(control,marker_name,&marker,1,0,XATTR_CREATE)!=0||
       fgetxattr(control,marker_name,&got,1,0,0)!=1||got!=marker) goto done;
    phase="ordinary-restricted-xattr-refusal";
    errno=0;
    if(fsetxattr(restricted,marker_name,&marker,1,0,XATTR_CREATE)==0||
       (errno!=EPERM&&errno!=EACCES)) goto done;
    errno=0;
    if(fgetxattr(restricted,marker_name,&got,1,0,0)!=-1||errno!=ENOATTR) goto done;
    phase="same-descriptor-recheck";
    if(!private_object(root,base,leaf,1,device,uid,&after)||
       root_identity.st_dev!=after.st_dev||root_identity.st_ino!=after.st_ino||
       !private_object(control,root,control_name,0,device,uid,NULL)||
       !private_object(restricted,root,restricted_name,0,device,uid,NULL)||
       !observe_acl(root,owner_uuid,1,&d0,&d1,&c0,&c1)||!observe_acl(control,owner_uuid,0,&c0,&c1,&d0,&d1)||
       !observe_acl(restricted,owner_uuid,1,&d0,&d1,&c0,&c1)||!verify_data(restricted)) goto done;
    if(!observe_reopen_lease(base,root,control,restricted,leaf,device,uid,owner_uuid,&d0,&d1,&c0,&c1,&phase)) goto done;
    ok=1;
done:
    if(ok) phase="exact-fixture-cleanup";
    // Exact known fixture objects only. Refuse cleanup of any substituted
    // or unexpected name; no recursive removal, and no permission repair.
    if(restricted>=0) {
        if(!remove_owned(root,restricted_name,restricted,0,uid,device)) ok=0;
        if(close(restricted)!=0) ok=0;
    }
    if(control>=0) {
        if(!remove_owned(root,control_name,control,0,uid,device)) ok=0;
        if(close(control)!=0) ok=0;
    }
    if(root>=0) {
        if(fchdir(base)!=0||!remove_owned(base,leaf,root,1,uid,device)) ok=0;
        if(close(root)!=0) ok=0;
    } else if(root_created) ok=0; // no held identity, no cleanup guess
    if(base>=0&&close(base)!=0) ok=0;
    if(dir_sec) filesec_free(dir_sec);
    if(file_sec) filesec_free(file_sec);
    if(control_sec) filesec_free(control_sec);
    if(deny_base) acl_free(deny_base);
    if(deny_create) acl_free(deny_create);
    if(control_base) acl_free(control_base);
    if(control_create) acl_free(control_create);
    if(!ok) {
        // Constant operation phase only; no paths, identities, ACLs,
        // raw error strings, contents, host credentials, or user information.
        printf("TORI_MAC_RESTRICTIVE_ACL_OBSERVATION status=unsupported-or-failed phase=%s app_ready=false release_ready=false\n",phase);
        return 2;
    }
    puts("TORI_MAC_RESTRICTIVE_ACL_OBSERVATION status=supported local_apfs=true exact_deny_only_acl=true owner_data_roundtrip=true ordinary_xattr_denied=true reopened_identity_acl=true independent_fd_lock_contended=true lock_reacquired_after_close=true cross_process_lock_verified=false no_acl_gate_changed=false app_ready=false release_ready=false");
    return 0;
}
