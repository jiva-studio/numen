package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchfunction/searchfunctiontest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/tagcache"
)

func (p plugin) serve(t *testing.T) *httptest.Server {
	t.Helper()
	handler, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": "plugin-token"}, func(s *server.Server) error {
		p.app.Mount(s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return web
}

func post(t *testing.T, web *httptest.Server, method string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+"/"+api.Service+"/"+method, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer plugin-token")
	req.Header.Set("Numen-Vault", "garden")
	res, err := web.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func closeBody(t *testing.T, res *http.Response) {
	t.Helper()
	if err := res.Body.Close(); err != nil {
		t.Log(err)
	}
}

func readTagMap(t *testing.T, web *httptest.Server) api.TagMap {
	t.Helper()
	res := post(t, web, api.MethodGetTagMap)
	defer closeBody(t, res)
	var got api.TagMap
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil && res.StatusCode == http.StatusOK {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GetTagMap = %d, want 200", res.StatusCode)
	}
	return got
}

func TestGetTagMapAnswersTheTagsOfTheNotesThatHaveAny(t *testing.T) {
	p := newPlugin(t, map[string]string{
		"a.md": "---\ntags: [river, delta]\n---\n", "b.md": "---\ntags: lake\n---\n", "c.md": "# no tags\n",
	})
	web := p.serve(t)

	got := readTagMap(t, web)

	want := map[string][]string{"a.md": {"river", "delta"}, "b.md": {"lake"}}
	if !maps.EqualFunc(got.Tags, want, slices.Equal) {
		t.Errorf("GetTagMap = %v, want %v", got.Tags, want)
	}
}

func TestGetTagMapAnswersTheUpdatedPathsAfterFilesChange(t *testing.T) {
	p := newPlugin(t, map[string]string{"a.md": "---\ntags: river\n---\n", "b.md": "---\ntags: lake\n---\n"})
	web := p.serve(t)
	readTagMap(t, web)

	p.vault.WriteFile("a.md", "---\ntags: [river, delta]\n---\n")
	p.vault.Remove("b.md")
	p.deliver(t, "onFilesChanged:garden")

	got := readTagMap(t, web)
	want := map[string][]string{"a.md": {"river", "delta"}}
	if !maps.EqualFunc(got.Tags, want, slices.Equal) {
		t.Errorf("GetTagMap = %v, want %v", got.Tags, want)
	}
}

func TestGetTagMapOfAVaultWithoutTagsAnswersAnEmptyMap(t *testing.T) {
	p := newPlugin(t, map[string]string{"a.md": "# no tags\n"})
	web := p.serve(t)

	got := readTagMap(t, web)

	if got.Tags == nil || len(got.Tags) != 0 {
		t.Errorf("GetTagMap = %v, want an empty map", got.Tags)
	}
}

func postWithVault(t *testing.T, web *httptest.Server, method, vault, payload string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+"/"+api.Service+"/"+method, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer plugin-token")
	if vault != "" {
		req.Header.Set("Numen-Vault", vault)
	}
	res, err := web.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer closeBody(t, res)
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, raw
}

func TestMountExposesToolsAndFunctions(t *testing.T) {
	p := newPlugin(t, map[string]string{"a.md": "---\ntags: [river]\n---\n"})
	web := p.serve(t)

	toolsClient := tools.NewClient(hostcall.Endpoint{BaseURL: web.URL, Token: "plugin-token"})
	list, err := toolsClient.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(list.Tools))
	for _, tool := range list.Tools {
		names = append(names, tool.GetName())
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"tag_add", "tag_list", "tag_remove", "tag_rename"}) {
		t.Fatalf("ListTools = %v, want tag_list, tag_add, tag_remove and tag_rename", names)
	}

	fnClient := searchfunctiontest.NewClient(web.Client(), web.URL, "plugin-token")
	found, err := fnClient.FindDocuments(t.Context(), searchfunctiontest.Call{Function: "hasAnyTag", VaultID: "garden"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(found.Paths, []string{"a.md"}) {
		t.Fatalf("FindDocuments = %v, want [a.md]", found.Paths)
	}
}

func TestAPIMissingVaultHeader(t *testing.T) {
	p := newPlugin(t, map[string]string{"a.md": "---\ntags: [river]\n---\n"})
	web := p.serve(t)

	for _, method := range []string{api.MethodGetTagMap, api.MethodGetTags, api.MethodSetTags} {
		status, body := postWithVault(t, web, method, "", "{}")
		if status == http.StatusOK || !strings.Contains(string(body), "the request names no vault") {
			t.Errorf("%s without vault = %d %s, want error naming no vault", method, status, body)
		}
	}
}

type failingRecentStore struct {
	tagcache.Store
	err error
}

func (s failingRecentStore) Read(ctx context.Context, name string) ([]byte, error) {
	if name == "recent.json" && s.err != nil {
		return nil, s.err
	}
	return s.Store.Read(ctx, name)
}

func TestAPIErrorPaths(t *testing.T) {
	v := hosttest.New("garden")
	v.WriteFile("a.md", "---\ntags: [river]\n---\n")
	isFailing := &atomic.Bool{}
	isFailing.Store(true)
	app, err := service.NewApp(func(id domain.VaultID) tagcache.Vault {
		return tagcache.Vault{
			Frontmatter: failingFrontmatter{Frontmatter: v.With(id), isFailing: isFailing},
			Feed:        v.With(id),
			Store:       v.Store().With(id),
			Properties:  v.With(id),
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	web := (plugin{vault: v, app: app}).serve(t)

	cases := []struct {
		method string
		want   string
	}{
		{api.MethodGetTagMap, "get the tag map"},
		{api.MethodGetTags, "get the tags"},
		{api.MethodSetTags, "set the tags"},
	}
	for _, c := range cases {
		status, body := postWithVault(t, web, c.method, "garden", "{}")
		if status == http.StatusOK || !strings.Contains(string(body), c.want) {
			t.Errorf("%s error = %d %s, want error containing %q", c.method, status, body, c.want)
		}
	}

	recentApp, err := service.NewApp(func(id domain.VaultID) tagcache.Vault {
		return tagcache.Vault{
			Frontmatter: v.With(id),
			Feed:        v.With(id),
			Store:       failingRecentStore{Store: v.Store().With(id), err: errors.New("recent read failed")},
			Properties:  v.With(id),
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	recentWeb := (plugin{vault: v, app: recentApp}).serve(t)
	status, body := postWithVault(t, recentWeb, api.MethodGetTags, "garden", "{}")
	if status == http.StatusOK || !strings.Contains(string(body), "get the recent tags") {
		t.Errorf("GetTags recent error = %d %s, want error containing %q", status, body, "get the recent tags")
	}
}
