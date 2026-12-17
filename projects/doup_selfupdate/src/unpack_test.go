package src

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg,
		}))
		_, err := tw.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func zipped(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestUnpack(t *testing.T) {
	release := map[string]string{"LICENSE": "license", "README.md": "readme"}
	with := func(name string) map[string]string {
		files := map[string]string{name: "executable"}
		for k, v := range release {
			files[k] = v
		}
		return files
	}

	cases := map[string]struct {
		asset   string
		archive func(t *testing.T) []byte
		want    string // "" when it fails
		wantErr string
	}{
		"tar.gz": {
			asset: "doup-linux-amd64.tar.gz", archive: func(t *testing.T) []byte { return tarGz(t, with("doup")) },
			want: "executable",
		},
		"tar.gz with ./": {
			asset: "doup-linux-amd64.tar.gz", archive: func(t *testing.T) []byte { return tarGz(t, with("./doup")) },
			want: "executable",
		},
		"zip": {
			asset: "doup-windows-amd64.zip", archive: func(t *testing.T) []byte { return zipped(t, with("doup.exe")) },
			want: "executable",
		},
		"tar.gz in a subdir": {
			asset: "doup-linux-amd64.tar.gz", archive: func(t *testing.T) []byte { return tarGz(t, with("bin/doup")) },
			wantErr: "doup-linux-amd64.tar.gz holds no doup",
		},
		"zip in a subdir": {
			asset: "doup-windows-amd64.zip", archive: func(t *testing.T) []byte { return zipped(t, with("bin/doup.exe")) },
			wantErr: "doup-windows-amd64.zip holds no doup.exe",
		},
		"Windows zip without doup.exe": {
			asset: "doup-windows-amd64.zip", archive: func(t *testing.T) []byte { return zipped(t, with("doup")) },
			wantErr: "doup-windows-amd64.zip holds no doup.exe",
		},
		"Archive without doup": {
			asset: "doup-linux-amd64.tar.gz", archive: func(t *testing.T) []byte { return tarGz(t, release) },
			wantErr: "doup-linux-amd64.tar.gz holds no doup",
		},
		"Zip without doup": {
			asset: "doup-windows-amd64.zip", archive: func(t *testing.T) []byte { return zipped(t, release) },
			wantErr: "doup-windows-amd64.zip holds no doup.exe",
		},
		"Not a tar.gz": {
			asset: "doup-linux-amd64.tar.gz", archive: func(*testing.T) []byte { return []byte("not an archive") },
			wantErr: "failed to unpack doup-linux-amd64.tar.gz",
		},
		"Not a zip": {
			asset: "doup-windows-amd64.zip", archive: func(*testing.T) []byte { return []byte("not an archive") },
			wantErr: "failed to unpack doup-windows-amd64.zip",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Unpack(&Asset{Name: tc.asset}, tc.archive(t))
			if tc.wantErr != "" {
				var unpack *UnpackError
				require.ErrorAs(t, err, &unpack)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}
}
