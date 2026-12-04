package imageloader

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"testing"
)

func TestKeyOfProxyCoverURLsDistinct(t *testing.T) {
	k1 := keyOf("http://127.0.0.1:54321/s/abc/cover?source=mediaserver%3Aemby&url=https%3A%2F%2Fcdn.example.com%2F1.enc")
	k2 := keyOf("http://127.0.0.1:54321/s/abc/cover?source=mediaserver%3Aemby&url=https%3A%2F%2Fcdn.example.com%2F2.enc")
	if k1 == k2 {
		t.Fatalf("proxy cover URLs collided on same cache key: %s", k1)
	}

	// Same target URL across different gateway ports/tokens should share cache key.
	k1Restart := keyOf("http://127.0.0.1:60000/s/xyz/cover?source=mediaserver%3Aemby&url=https%3A%2F%2Fcdn.example.com%2F1.enc")
	if k1 != k1Restart {
		t.Fatalf("expected stable key across gateway restarts: %s vs %s", k1, k1Restart)
	}
}

func TestLiveHEICDecode(t *testing.T) {
	if os.Getenv("VELAN_LIVE_PROBE") != "1" {
		t.Skip("set VELAN_LIVE_PROBE=1")
	}
	l := New(t.TempDir(), func(func()) {})
	u := "https://p3-reading-sign.fqnovelpic.com/novel-pic/f01cba40a710db08f5abfad54bd3209a~tplv-81nmtwyey9-superreso-aifit:400:0.heic?lk3s=ae45642e&x-expires=1801296544&x-signature=hADlBkxzqxjWVauWe4uj7h%2FZIAY%3D"
	bmp, fresh, err := l.fetchOrDisk(keyOf(u), u)
	t.Logf("bmp=%v fresh=%v err=%v", bmp != nil, fresh, err)
	if err != nil {
		t.Fatalf("fetchOrDisk failed: %v", err)
	}
	data, err := os.ReadFile(l.dir + "/" + keyOf(u) + ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("cached jpg bytes=%d", len(data))
	if len(data) < 10000 {
		t.Fatalf("decoded HEIC image looks blank (%d bytes)", len(data))
	}
}

func TestIsCorruptBlackCache(t *testing.T) {
	black := image.NewRGBA(image.Rect(0, 0, 400, 572))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, black, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	if !isCorruptBlackCache(buf.Bytes()) {
		t.Fatalf("expected 400x572 all-black JPEG (%d bytes) to be detected as corrupt cache", buf.Len())
	}
}
