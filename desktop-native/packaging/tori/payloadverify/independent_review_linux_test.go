package payloadverify

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// CDATA or equivalent split text can carry trailing whitespace in an identity
// key/value. It is not ignorable layout text inside a plist value.
func TestIndependentPlistValueTextMustBeExact(t *testing.T) {
	for _, tc := range []struct{ name, old, new string }{
		{"trailing CDATA value", "<string>Tori</string>", "<string>Tori<![CDATA[ ]]></string>"},
		{"trailing CDATA key", "<key>CFBundleName</key>", "<key>CFBundleName<![CDATA[ ]]></key>"},
		{"trailing CDATA version", "<string>0.1.0</string>", "<string>0.1.0<![CDATA[\n]]></string>"},
		{"non-XML-whitespace layout", "</dict></plist>", "</dict>\u00a0</plist>"},
		{"non-XML-whitespace trailing", "</dict></plist>", "</dict></plist>\u00a0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := sample(t, "macos-arm64")
			p := "Tori.app/Contents/Info.plist"
			raw := bytes.Replace(f.content[p], []byte(tc.old), []byte(tc.new), 1)
			if bytes.Equal(raw, f.content[p]) {
				t.Fatal("mutation missed fixture")
			}
			for i, row := range f.native.Files {
				if row.Path == p {
					f.native.Files[i] = evidence(row.Role, row.Path, raw)
				}
			}
			writeFile(t, leafPath(f, p), raw)
			f.writeNative(t)
			refused(t, f)
		})
	}
}

// The stage and receipt input parents must meet the same immediate
// owner-control boundary. A 0700 payload under a replaceable 0777 parent
// is not the stated private input root boundary.
func TestIndependentPayloadParentMustBeOwnerControlled(t *testing.T) {
	for _, mode := range []os.FileMode{0777, 0720, 0702} {
		t.Run(mode.String(), func(t *testing.T) {
			f := sample(t, "windows-x64")
			d := filepath.Join(filepath.Dir(f.req.PayloadRoot), "writable-parent")
			if err := os.Mkdir(d, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(d, "private-payload")
			if err := os.Rename(f.req.PayloadRoot, path); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(d, mode); err != nil {
				t.Fatal(err)
			}
			f.req.PayloadRoot = path
			refused(t, f)
		})
	}
}

func TestIndependentStrictPlistAcceptsReviewedXMLLayout(t *testing.T) {
	f := sample(t, "macos-arm64")
	p := "Tori.app/Contents/Info.plist"
	raw := bytes.Replace(f.content[p], []byte("</dict></plist>"), []byte("</dict>\n\r\t </plist>\r\n"), 1)
	// Character entities are semantically identical text; this is not an
	// extra separate node, and must remain a valid exact identity value.
	raw = bytes.Replace(raw, []byte("<string>Tori</string>"), []byte("<string>Tor&#105;</string>"), 1)
	for i, row := range f.native.Files {
		if row.Path == p {
			f.native.Files[i] = evidence(row.Role, row.Path, raw)
		}
	}
	writeFile(t, leafPath(f, p), raw)
	f.writeNative(t)
	if err := os.Chmod(filepath.Dir(f.req.PayloadRoot), 0755); err != nil {
		t.Fatal(err)
	}
	r, err := Verify(f.req)
	if err != nil || !r.PayloadVerified || r.ReleaseReady || r.RuntimeVerified || r.PackageReady {
		t.Fatalf("reviewed layout rejected: %+v %v", r, err)
	}
}
