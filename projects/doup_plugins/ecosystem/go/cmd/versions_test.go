package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

type transport func(*http.Request) (*http.Response, error)

func (tr transport) RoundTrip(req *http.Request) (*http.Response, error) { return tr(req) }

func source(data map[string]string) *plugin {
	tr := transport(func(r *http.Request) (*http.Response, error) {
		text, ok := data[r.URL.Path]
		code := 200
		if !ok {
			code = 404
		}
		if text == "outage" {
			code = 503
		}
		return &http.Response{
			StatusCode: code,
			Status:     http.StatusText(code),
			Body:       io.NopCloser(strings.NewReader(text)),
		}, nil
	})
	return &plugin{
		config: config{proxy: "https://source.test/base"},
		http:   &http.Client{Transport: &limitedTransport{base: tr, slots: make(chan struct{}, 1)}},
	}
}

func TestSelection(t *testing.T) {
	g := fixture(t, map[string]string{
		"go.mod":   "module app\ngo 1.27.5\nrequire example.org/Lib v1.0.0\nexclude example.org/Lib v1.3.0\n",
		"b/go.mod": "module b\ngo 1.26.0\nrequire example.org/Lib v1.1.0\nreplace example.org/Lib v1.4.0 => other.org/lib v1.0.1\n",
	}).groups["example.org/Lib"]
	const base = "/base/example.org/!lib/@v/"
	const mod = "module example.org/Lib\ngo 1.26.0\n"
	data := map[string]string{
		base + "list":       "v1.0.0\nv1.1.0\nv1.2.0\nv1.3.0\nv1.4.0\nv1.5.0\nv1.6.0\nv1.7.0\nv1.8.0-beta.1",
		base + "v1.7.0.mod": mod + "retract [v1.6.0, v1.7.0]\n",
		base + "v1.5.0.mod": "module example.org/Lib\ngo 1.27.0\n",
		base + "v1.4.0.mod": mod, base + "v1.3.0.mod": mod, base + "v1.2.0.mod": mod, base + "v1.1.0.mod": mod,
	}
	p := source(data)
	got, err := p.lookup(t.Context(), g, "")
	require.NoError(t, err)
	require.Equal(t, &sdk.Versions{Next: "v1.2.0"}, got)
	for _, v := range []string{"v1.7.0", "v1.6.0", "v1.0.0"} {
		got, err = p.lookup(t.Context(), g, v)
		require.NoError(t, err)
		require.Nil(t, got)
	}
	for text, want := range map[string]error{"not-a-version": sdk.ErrInvalidResponse, "outage": sdk.ErrHTTP} {
		data[base+"list"] = text
		_, err = p.lookup(t.Context(), g, "")
		require.ErrorIs(t, err, want)
	}
	delete(data, base+"list")
	_, err = p.lookup(t.Context(), g, "")
	require.ErrorIs(t, err, sdk.ErrNotFound)
}

func TestSourceLimit(t *testing.T) {
	p := source(map[string]string{})
	first, err := p.http.Get(p.proxy)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = p.tags(ctx, "example.org/lib")
	require.ErrorIs(t, err, sdk.ErrHTTP)
	require.NoError(t, first.Body.Close())
}

func TestMajorIdentities(t *testing.T) {
	for _, tc := range []struct{ name, current, target, latest string }{
		{"gopkg.in/yaml.v2", "v2.1.0", "gopkg.in/yaml.v3", "v3.0.0"},
		{"github.com/a/b", "v1.0.0", "github.com/a/b/v2", "v2.0.0"},
	} {
		g := fixture(t, map[string]string{"go.mod": "module app\ngo 1.26.0\nrequire " + tc.name + " " + tc.current + "\n"}).groups[tc.name]
		a, b := "/base/"+tc.name+"/@v/", "/base/"+tc.target+"/@v/"
		data := map[string]string{
			a + "list":              tc.current,
			a + tc.current + ".mod": "module " + tc.name,
			b + "list":              tc.latest,
			b + tc.latest + ".mod":  "module " + tc.target,
		}
		p := source(data)
		got, err := p.lookup(t.Context(), g, "")
		require.NoError(t, err)
		require.Equal(t, &sdk.Versions{Next: tc.current, Latest: &tc.latest}, got)
		data[b+tc.latest+".mod"] = "module unrelated.org/path"
		got, err = p.lookup(t.Context(), g, "")
		require.NoError(t, err)
		require.Nil(t, got)
	}
}

func TestUntaggedAndIncompatible(t *testing.T) {
	const older = "v0.0.0-20260101000000-aaaaaaaaaaaa"
	const newer = "v0.0.0-20260201000000-bbbbbbbbbbbb"
	const base = "/base/example.org/lib/"
	g := fixture(t, map[string]string{"go.mod": "module app\nrequire example.org/lib " + older}).groups["example.org/lib"]
	for _, v := range []string{newer, "v2.0.0+incompatible"} {
		data := map[string]string{base + "@v/list": v, base + "@v/" + v + ".mod": "module example.org/lib"}
		if v == newer {
			data[base+"@v/list"] = ""
			data[base+"@latest"] = `{"Version":"` + newer + `"}`
		}
		p := source(data)
		got, err := p.lookup(t.Context(), g, "")
		require.NoError(t, err)
		require.Equal(t, &sdk.Versions{Next: v}, got)
	}
}

func TestForkAndDestination(t *testing.T) {
	for _, extra := range []string{"replace a.org/m => x.org/lib v1.1.0", "require x.org/lib/v2 v2.2.0"} {
		g := fixture(t, map[string]string{"go.mod": "module app\nrequire x.org/lib v1.0.0\n" + extra}).groups["x.org/lib"]
		p := source(map[string]string{
			"/base/x.org/lib/@v/list": "v1.1.0", "/base/x.org/lib/@v/v1.1.0.mod": "module x.org/lib",
			"/base/x.org/lib/v2/@v/list": "v2.0.0", "/base/x.org/lib/v2/@v/v2.0.0.mod": "module x.org/lib/v2",
		})
		got, err := p.lookup(t.Context(), g, "")
		require.NoError(t, err)
		require.Equal(t, &sdk.Versions{Next: "v1.1.0"}, got)
	}
}

func TestLaggingOccurrence(t *testing.T) {
	g := fixture(t, map[string]string{
		"a/go.mod": "module a\nrequire example.org/lib v1.0.0\n",
		"b/go.mod": "module b\nrequire example.org/lib v1.2.0\n",
	}).groups["example.org/lib"]
	p := source(map[string]string{
		"/base/example.org/lib/@v/list":       "v1.0.0\nv1.1.0\nv1.2.0",
		"/base/example.org/lib/@v/v1.2.0.mod": "module example.org/lib",
	})
	got, err := p.lookup(t.Context(), g, "")
	require.NoError(t, err)
	require.Equal(t, &sdk.Versions{Next: "v1.2.0"}, got)
}
