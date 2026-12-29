package webapp

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestCompressedAssets(t *testing.T) {
	const script = "console.log('banyan')"
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	_, _ = writer.Write([]byte(script))
	_ = writer.Close()
	assets := &Assets{files: fstest.MapFS{
		"assets/app.js.gz":  {Data: packed.Bytes()},
		"assets/font.woff2": {Data: []byte("font")},
	}}

	for _, test := range []struct{ path, accept, encoding, contentType, body string }{
		{"/assets/app.js", "gzip, deflate, br", "gzip", "text/javascript; charset=utf-8", packed.String()},
		{"/assets/app.js", "br;q=1, gzip;q=0.5", "gzip", "text/javascript; charset=utf-8", packed.String()},
		{"/assets/app.js", "", "", "text/javascript; charset=utf-8", script},
		{"/assets/app.js", "gzip;q=0", "", "text/javascript; charset=utf-8", script},
		{"/assets/font.woff2", "gzip", "", "font/woff2", "font"},
	} {
		request := httptest.NewRequest(http.MethodGet, test.path, nil)
		request.Header.Set("Accept-Encoding", test.accept)
		response := httptest.NewRecorder()
		assets.ServeHTTP(response, request)
		if response.Code != http.StatusOK || response.Header().Get("Content-Encoding") != test.encoding ||
			response.Header().Get("Content-Type") != test.contentType || response.Body.String() != test.body {
			t.Errorf("%s with %q: got %d, %v, %q", test.path, test.accept, response.Code, response.Header(), response.Body)
		}
	}
}
