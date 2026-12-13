package mapbench

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/klauspost/compress/zstd"
	omnibuf "github.com/omnibuf/omnibuf-go"
	"google.golang.org/protobuf/encoding/protowire"
)

type UintMapField1 struct {
	Entries map[string]uint32 `omnibuf:"1"`
}

type UintMapField16 struct {
	Entries map[string]uint32 `omnibuf:"16"`
}

type StringMapField1 struct {
	Entries map[string]string `omnibuf:"1"`
}

type StringMapField16 struct {
	Entries map[string]string `omnibuf:"16"`
}

// Deterministic Protobuf map<string, uint32> wire encoding (sorted keys for reproducible compression).
func marshalProtoUintMap(fieldNum protowire.Number, m map[string]uint32) []byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	var out, entry []byte
	for _, k := range keys {
		v := m[k]
		entry = entry[:0]
		if k != "" {
			entry = protowire.AppendTag(entry, 1, protowire.BytesType)
			entry = protowire.AppendString(entry, k)
		}
		if v != 0 {
			entry = protowire.AppendTag(entry, 2, protowire.VarintType)
			entry = protowire.AppendVarint(entry, uint64(v))
		}
		out = protowire.AppendTag(out, fieldNum, protowire.BytesType)
		out = protowire.AppendBytes(out, entry)
	}
	return out
}

func unmarshalProtoUintMap(data []byte, fieldNum protowire.Number) (map[string]uint32, error) {
	m := make(map[string]uint32)
	for len(data) > 0 {
		num, typ, n := protowire.ConsumeTag(data)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		data = data[n:]
		if num != fieldNum || typ != protowire.BytesType {
			n = protowire.ConsumeFieldValue(num, typ, data)
			if n < 0 {
				return nil, protowire.ParseError(n)
			}
			data = data[n:]
			continue
		}
		entry, n := protowire.ConsumeBytes(data)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		data = data[n:]

		var k string
		var v uint32
		for len(entry) > 0 {
			enum, etyp, en := protowire.ConsumeTag(entry)
			if en < 0 {
				return nil, protowire.ParseError(en)
			}
			entry = entry[en:]
			switch {
			case enum == 1 && etyp == protowire.BytesType:
				s, sn := protowire.ConsumeString(entry)
				if sn < 0 {
					return nil, protowire.ParseError(sn)
				}
				k = s
				entry = entry[sn:]
			case enum == 2 && etyp == protowire.VarintType:
				u, un := protowire.ConsumeVarint(entry)
				if un < 0 {
					return nil, protowire.ParseError(un)
				}
				v = uint32(u)
				entry = entry[un:]
			default:
				sn := protowire.ConsumeFieldValue(enum, etyp, entry)
				if sn < 0 {
					return nil, protowire.ParseError(sn)
				}
				entry = entry[sn:]
			}
		}
		m[k] = v
	}
	return m, nil
}

func marshalProtoStringMap(fieldNum protowire.Number, m map[string]string) []byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	var out, entry []byte
	for _, k := range keys {
		v := m[k]
		entry = entry[:0]
		if k != "" {
			entry = protowire.AppendTag(entry, 1, protowire.BytesType)
			entry = protowire.AppendString(entry, k)
		}
		if v != "" {
			entry = protowire.AppendTag(entry, 2, protowire.BytesType)
			entry = protowire.AppendString(entry, v)
		}
		out = protowire.AppendTag(out, fieldNum, protowire.BytesType)
		out = protowire.AppendBytes(out, entry)
	}
	return out
}

func gzipSize(data []byte) int {
	var buf bytes.Buffer
	w, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = w.Write(data)
	_ = w.Close()
	return buf.Len()
}

func zstdSize(data []byte) int {
	enc, _ := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	defer enc.Close()
	return len(enc.EncodeAll(data, nil))
}

func genLatencyMap(n int) map[string]uint32 {
	rng := rand.New(rand.NewPCG(42, 101))
	regions := []string{"fra", "ams", "iad", "nrt", "syd", "lhr", "cdg", "sin", "sjc", "ord", "dfw", "gru", "bom", "icn", "yyz", "arn", "zrh", "waw", "mad", "lax"}
	m := make(map[string]uint32, n)
	for i := 0; i < n; i++ {
		k := fmt.Sprintf("%s-%03d", regions[i%len(regions)], i/len(regions)+1)
		// Realistic POP RTTs: 1..250 ms
		m[k] = uint32(1 + rng.IntN(250))
	}
	return m
}

func genSmallCounterMap(n int) map[string]uint32 {
	rng := rand.New(rand.NewPCG(7, 99))
	m := make(map[string]uint32, n)
	for i := 0; i < n; i++ {
		k := fmt.Sprintf("node-%04d", i)
		// Single-digit counts 1..9 (e.g. error counts, retries, active shards)
		m[k] = uint32(1 + rng.IntN(9))
	}
	return m
}

func genLabelMap(n int) map[string]string {
	rng := rand.New(rand.NewPCG(13, 37))
	envs := []string{"prod", "staging", "dev", "canary"}
	teams := []string{"core", "edge", "billing", "search", "infra", "data"}
	m := make(map[string]string, n)
	for i := 0; i < n; i++ {
		k := fmt.Sprintf("svc.%s.k%04d", teams[i%len(teams)], i)
		v := fmt.Sprintf("%s-%03d", envs[rng.IntN(len(envs))], rng.IntN(1000))
		m[k] = v
	}
	return m
}

func reportRow(t *testing.T, label string, j, p, o []byte) {
	t.Helper()
	fmt.Printf("%-36s | %7d / %6d / %6d | %7d / %6d / %6d | %7d / %6d / %6d\n",
		label,
		len(j), gzipSize(j), zstdSize(j),
		len(p), gzipSize(p), zstdSize(p),
		len(o), gzipSize(o), zstdSize(o),
	)
}

var detOmni = omnibuf.MarshalOptions{Deterministic: true}

func TestMapSizes(t *testing.T) {
	// Verify the 5-entry example from the post
	ex5 := map[string]uint32{"fra": 12, "ams": 8, "iad": 24, "nrt": 95, "syd": 142}
	j5, _ := json.Marshal(ex5)
	p5 := marshalProtoUintMap(1, ex5)
	o5, err := detOmni.Marshal(&UintMapField1{Entries: ex5})
	if err != nil {
		t.Fatalf("omnibuf marshal ex5: %v", err)
	}
	fmt.Printf("5-entry example: JSON=%d B, Protobuf=%d B, OmniBuf=%d B\n", len(j5), len(p5), len(o5))
	fmt.Printf("  OmniBuf hex: %x\n\n", o5)

	fmt.Printf("%-36s | %-25s | %-25s | %-25s\n",
		"Workload", "JSON (raw/gz/zstd)", "Protobuf (raw/gz/zstd)", "OmniBuf (raw/gz/zstd)")
	fmt.Println("-------------------------------------+---------------------------+---------------------------+---------------------------")

	for _, n := range []int{50, 250, 1000} {
		lat := genLatencyMap(n)
		j, _ := json.Marshal(lat)
		p1 := marshalProtoUintMap(1, lat)
		o1, err := detOmni.Marshal(&UintMapField1{Entries: lat})
		if err != nil {
			t.Fatal(err)
		}
		reportRow(t, fmt.Sprintf("map<str,u32> RTTs f#1 (%d)", n), j, p1, o1)

		p16 := marshalProtoUintMap(16, lat)
		o16, err := detOmni.Marshal(&UintMapField16{Entries: lat})
		if err != nil {
			t.Fatal(err)
		}
		reportRow(t, fmt.Sprintf("map<str,u32> RTTs f#16 (%d)", n), j, p16, o16)
	}

	fmt.Println("-------------------------------------+---------------------------+---------------------------+---------------------------")
	for _, n := range []int{50, 250, 1000} {
		cnt := genSmallCounterMap(n)
		j, _ := json.Marshal(cnt)
		p1 := marshalProtoUintMap(1, cnt)
		o1, err := detOmni.Marshal(&UintMapField1{Entries: cnt})
		if err != nil {
			t.Fatal(err)
		}
		reportRow(t, fmt.Sprintf("map<str,u32> 1-9 f#1 (%d)", n), j, p1, o1)
	}

	fmt.Println("-------------------------------------+---------------------------+---------------------------+---------------------------")
	for _, n := range []int{50, 250, 1000} {
		lbl := genLabelMap(n)
		j, _ := json.Marshal(lbl)
		p1 := marshalProtoStringMap(1, lbl)
		o1, err := detOmni.Marshal(&StringMapField1{Entries: lbl})
		if err != nil {
			t.Fatal(err)
		}
		reportRow(t, fmt.Sprintf("map<str,str> labels f#1 (%d)", n), j, p1, o1)

		p16 := marshalProtoStringMap(16, lbl)
		o16, err := detOmni.Marshal(&StringMapField16{Entries: lbl})
		if err != nil {
			t.Fatal(err)
		}
		reportRow(t, fmt.Sprintf("map<str,str> labels f#16 (%d)", n), j, p16, o16)
	}
}

func BenchmarkDecodeLatency1000(b *testing.B) {
	lat := genLatencyMap(1000)
	jBytes, _ := json.Marshal(lat)
	pBytes := marshalProtoUintMap(1, lat)
	oBytes, err := omnibuf.Marshal(&UintMapField1{Entries: lat})
	if err != nil {
		b.Fatal(err)
	}

	b.Run("JSON", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var out map[string]uint32
			if err := json.Unmarshal(jBytes, &out); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Protobuf_protowire", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, err := unmarshalProtoUintMap(pBytes, 1)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("OmniBuf_struct", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var out UintMapField1
			if err := omnibuf.Unmarshal(oBytes, &out); err != nil {
				b.Fatal(err)
			}
		}
	})
}
