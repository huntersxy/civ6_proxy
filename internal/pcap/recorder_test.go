package pcap

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecorderWritesRawIPv4PCAPAndRotatesHourly(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, time.January, 1, 12, 59, 59, 0, time.Local)
	recorder, err := newRecorderAt(dir, "AB4T-DNES", 72*time.Hour, start)
	if err != nil {
		t.Fatal(err)
	}
	recorder.recordAt(start, []byte{0x45, 0x00, 0x01})
	nextHour := start.Add(2 * time.Second)
	recorder.recordAt(nextHour, []byte{0x45, 0x01, 0x02, 0x03})
	if err := recorder.Close(); err != nil {
		t.Fatal(err)
	}
	if written, dropped := recorder.Stats(); written != 2 || dropped != 0 {
		t.Fatalf("written=%d dropped=%d", written, dropped)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected one file per day, got %d", len(entries))
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) < 24+16+3 || binary.LittleEndian.Uint32(data[:4]) != 0xa1b2c3d4 ||
			binary.LittleEndian.Uint16(data[4:6]) != 2 || binary.LittleEndian.Uint16(data[6:8]) != 4 ||
			binary.LittleEndian.Uint32(data[16:20]) != snapLength || binary.LittleEndian.Uint32(data[20:24]) != linkTypeRaw {
			t.Fatalf("invalid PCAP header in %s", entry.Name())
		}
		capturedLength := int(binary.LittleEndian.Uint32(data[32:36]))
		if capturedLength <= 0 || len(data) != 24+16+capturedLength {
			t.Fatalf("invalid PCAP record in %s", entry.Name())
		}
	}
}

func TestPruneExpiredRemovesOnlyOldPCAPFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	oldPCAP := filepath.Join(dir, "old.pcap")
	recentPCAP := filepath.Join(dir, "recent.PCAP")
	oldLog := filepath.Join(dir, "old.log")
	for _, path := range []string{oldPCAP, recentPCAP, oldLog} {
		if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := now.Add(-73 * time.Hour)
	if err := os.Chtimes(oldPCAP, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(oldLog, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := pruneExpired(dir, now.Add(-DefaultRetention), ""); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{oldPCAP, recentPCAP, oldLog} {
		_, err := os.Stat(path)
		wantMissing := path == oldPCAP
		if wantMissing != os.IsNotExist(err) {
			t.Fatalf("path %s missing=%v, want %v", path, os.IsNotExist(err), wantMissing)
		}
	}
}

func TestRecorderCloseFlushesQueuedPackets(t *testing.T) {
	dir := t.TempDir()
	recorder, err := newRecorderAt(dir, "room", DefaultRetention, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		recorder.Record([]byte{byte(i)})
	}
	capturePath := recorder.Path()
	if err := recorder.Close(); err != nil {
		t.Fatal(err)
	}
	if recorder.Path() != capturePath {
		t.Fatal("recorder lost the last capture path")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("capture files=%d err=%v", len(entries), err)
	}
	data, err := os.Open(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	if _, err := data.Seek(24, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	count := 0
	for {
		var header [16]byte
		if _, err := io.ReadFull(data, header[:]); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		length := int(binary.LittleEndian.Uint32(header[8:12]))
		if _, err := io.CopyN(io.Discard, data, int64(length)); err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 100 {
		t.Fatalf("wrote %d records, want 100", count)
	}
}

func TestRecorderCopiesPacketsBeforeReturning(t *testing.T) {
	recorder, err := newRecorderAt(t.TempDir(), "room", DefaultRetention, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	packet := []byte{0x45, 0x10, 0x20}
	recorder.Record(packet)
	packet[1], packet[2] = 0xff, 0xff
	path := recorder.Path()
	if err := recorder.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[40:]) != string([]byte{0x45, 0x10, 0x20}) {
		t.Fatalf("recorded bytes changed after capture: %x", data[40:])
	}
}

func TestCompressOldCapturesAndPruneGzip(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)

	writeCap := func(name string, payload []byte, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, payload, 0o644); err != nil {
			t.Fatal(err)
		}
		ts := now.Add(-age)
		_ = os.Chtimes(p, ts, ts)
		return p
	}

	payloadExpired := []byte("expired-room-pcap-bytes")
	payloadOld := []byte("older-room-pcap-bytes-lossless")
	payloadCur1 := []byte("active-room-hour1")
	payloadCur2 := []byte("active-room-hour2")

	pExpired := writeCap("civ6relay-20261015-10-OLD1.pcap", payloadExpired, 45*24*time.Hour)
	pOld := writeCap("civ6relay-20261128-10-OLD2.pcap", payloadOld, 24*time.Hour)
	pCur1 := writeCap("civ6relay-20261129-10-CUR1.pcap", payloadCur1, 2*time.Hour)
	pCur2 := writeCap("civ6relay-20261129-11-CUR1.pcap", payloadCur2, time.Hour)

	if err := CompressOldCaptures(dir, pCur2); err != nil {
		t.Fatalf("CompressOldCaptures: %v", err)
	}

	if _, err := os.Stat(pCur1); err != nil {
		t.Fatalf("expected same active room hour1 pcap kept plain: %v", err)
	}
	if _, err := os.Stat(pCur2); err != nil {
		t.Fatalf("expected active pcap kept plain: %v", err)
	}
	if _, err := os.Stat(pOld); !os.IsNotExist(err) {
		t.Fatalf("expected old pcap replaced by .gz, stat err=%v", err)
	}
	if _, err := os.Stat(pExpired); !os.IsNotExist(err) {
		t.Fatalf("expected expired pcap replaced by .gz, stat err=%v", err)
	}

	f, err := os.Open(pOld + ".gz")
	if err != nil {
		t.Fatalf("open pOld.gz: %v", err)
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	gotOld, err := io.ReadAll(gz)
	_ = gz.Close()
	_ = f.Close()
	if err != nil || !bytes.Equal(gotOld, payloadOld) {
		t.Fatalf("decompressed mismatch: err=%v got=%q want=%q", err, gotOld, payloadOld)
	}

	if err := pruneExpired(dir, now.Add(-DefaultRetention), pCur2); err != nil {
		t.Fatalf("pruneExpired: %v", err)
	}
	if _, err := os.Stat(pExpired + ".gz"); !os.IsNotExist(err) {
		t.Fatalf("expected expired .pcap.gz pruned, stat err=%v", err)
	}
	if _, err := os.Stat(pOld + ".gz"); err != nil {
		t.Fatalf("expected recent .pcap.gz retained: %v", err)
	}
}
