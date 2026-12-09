package s3

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// memS3 is a minimal in-memory S3 (path-style) covering PutObject,
// GetObject, DeleteObject and ListObjectsV2 on a single bucket.
type memS3 struct {
	mu   sync.Mutex
	objs map[string][]byte
}

func (m *memS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// path: /bucket[/key...]
	p := strings.TrimPrefix(r.URL.Path, "/")
	_, key, _ := strings.Cut(p, "/")
	switch {
	case r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2":
		pre := r.URL.Query().Get("prefix")
		var keys []string
		for k := range m.objs {
			if strings.HasPrefix(k, pre) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		type content struct {
			Key  string
			Size int
		}
		out := struct {
			XMLName     xml.Name `xml:"ListBucketResult"`
			IsTruncated bool
			Contents    []content
		}{}
		for _, k := range keys {
			out.Contents = append(out.Contents, content{k, len(m.objs[k])})
		}
		w.Header().Set("Content-Type", "application/xml")
		_ = xml.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		m.objs[key] = b
	case r.Method == http.MethodGet:
		b, ok := m.objs[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`<Error><Code>NoSuchKey</Code></Error>`))
			return
		}
		_, _ = w.Write(b)
	case r.Method == http.MethodDelete:
		delete(m.objs, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestListRoundTripsKeysForAnyStorePrefix(t *testing.T) {
	keys := []string{"a.txt", "dir/b.txt", "dir/sub/c.txt", "dir-old/d.txt"}
	for _, prefix := range []string{"events/", "events", "events//", "a/b/", ""} {
		t.Run("prefix="+prefix, func(t *testing.T) {
			srv := httptest.NewServer(&memS3{objs: map[string][]byte{}})
			defer srv.Close()
			c := s3.New(s3.Options{
				Region:       "us-east-1",
				BaseEndpoint: aws.String(srv.URL),
				UsePathStyle: true,
				Credentials:  credentials.NewStaticCredentialsProvider("k", "s", ""),
			})
			s := New(c, "b", prefix)
			ctx := context.Background()
			for _, k := range keys {
				if err := s.Put(ctx, k, strings.NewReader("x"), "text/plain"); err != nil {
					t.Fatalf("put %s: %v", k, err)
				}
			}

			list := func(p string) []string {
				t.Helper()
				objs, err := s.List(ctx, p)
				if err != nil {
					t.Fatalf("list %q: %v", p, err)
				}
				var got []string
				for _, o := range objs {
					got = append(got, o.Key)
				}
				sort.Strings(got)
				return got
			}
			eq := func(got, want []string) {
				t.Helper()
				sort.Strings(want)
				if strings.Join(got, "|") != strings.Join(want, "|") {
					t.Fatalf("got %v, want %v", got, want)
				}
			}

			all := list("")
			eq(all, append([]string(nil), keys...))
			for _, k := range all {
				rc, err := s.Get(ctx, k)
				if err != nil {
					t.Fatalf("get listed key %q: %v", k, err)
				}
				rc.Close()
			}
			eq(list("dir/"), []string{"dir/b.txt", "dir/sub/c.txt"})
			eq(list("dir"), []string{"dir/b.txt", "dir/sub/c.txt", "dir-old/d.txt"})
		})
	}
}
