//go:build static && system_libgit2
// +build static,system_libgit2

package git

/*
#cgo pkg-config: libgit2 --static
#cgo CFLAGS: -DGIT_STATIC
#include <git2.h>

// The compile-time version and ABI capability checks are centralized here.
#include "git2go_version_check.h"
*/
import "C"

// Force cgo to type-check Build_*.go (and therefore git2go_version_check.h)
// before lower-case files so libgit2 v2.0.0-rc.1 triggers the guard diagnostic.
var _ C.git2go_requires_libgit2_v2_0_0_final_not_rc1
