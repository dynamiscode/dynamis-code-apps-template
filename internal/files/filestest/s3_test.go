package filestest

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestS3VersionedRangesSurviveOverwrite(t *testing.T) {
	endpoint := S3Endpoint(t) + "/bucket/object"
	request := func(method, url, body, byteRange string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, url, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "AWS4-HMAC-SHA256 test")
		if byteRange != "" {
			req.Header.Set("Range", byteRange)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(data)
	}

	put, _ := request(http.MethodPut, endpoint, "abcdefgh", "")
	first := put.Header.Get("x-amz-version-id")
	if put.StatusCode != http.StatusOK || first == "" || first == "null" {
		t.Fatalf("first PUT status %d, version %q", put.StatusCode, first)
	}
	head, _ := request(http.MethodHead, endpoint, "", "")
	if head.StatusCode != http.StatusOK || head.Header.Get("x-amz-version-id") != first || head.ContentLength != 8 {
		t.Fatalf("HEAD status %d, version %q, length %d", head.StatusCode, head.Header.Get("x-amz-version-id"), head.ContentLength)
	}
	put, _ = request(http.MethodPut, endpoint, "replacement", "")
	second := put.Header.Get("x-amz-version-id")
	if put.StatusCode != http.StatusOK || second == "" || second == "null" || second == first {
		t.Fatalf("second PUT status %d, version %q", put.StatusCode, second)
	}
	resp, body := request(http.MethodGet, endpoint+"?versionId="+first, "", "bytes=2-5")
	if resp.StatusCode != http.StatusPartialContent || resp.Header.Get("x-amz-version-id") != first || resp.Header.Get("Content-Range") != "bytes 2-5/8" || resp.ContentLength != 4 || body != "cdef" {
		t.Fatalf("range status %d, version %q, range %q, length %d, body %q", resp.StatusCode, resp.Header.Get("x-amz-version-id"), resp.Header.Get("Content-Range"), resp.ContentLength, body)
	}
	head, _ = request(http.MethodHead, endpoint, "", "")
	if head.Header.Get("x-amz-version-id") != second || head.ContentLength != 11 {
		t.Fatalf("latest HEAD version %q, length %d", head.Header.Get("x-amz-version-id"), head.ContentLength)
	}
	missing, _ := request(http.MethodGet, endpoint+"?versionId=missing", "", "bytes=0-1")
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown version status %d", missing.StatusCode)
	}
}
