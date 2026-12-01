//go:build !thirdparty || noplugin

package main

import "errors"

// thirdParty needs the third-party client library, which only the thirdparty build
// carries, so the other builds stay the size of what they measure.
func thirdParty(t target) {
	fail(errors.New("this build has no third-party client: build with -tags thirdparty for mode b"))
}
