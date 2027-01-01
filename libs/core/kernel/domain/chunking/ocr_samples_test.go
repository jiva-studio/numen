package chunking

import (
	"strconv"
	"strings"
	"testing"
)

func TestMeasureExistingChecks(t *testing.T) {
	samples := strings.Split(ocrSamples, "\n")
	classes := make(map[string]string)
	for _, line := range samples {
		fields := strings.Fields(line)
		if len(fields) > 2 && fields[0] == "SAMPLE" {
			classes[fields[1]] = fields[2]
		}
	}
	type counts struct{ total, both, dirty int }
	groups := map[string]counts{}
	for _, line := range samples {
		parts := strings.SplitN(line, " ", 4)
		if len(parts) != 4 || parts[0] != "READ" || parts[3] == "\"\"" {
			continue
		}
		text, err := strconv.Unquote(parts[3])
		if err != nil {
			t.Fatal(err)
		}
		class := classes[parts[1]]
		if class == "" {
			t.Fatal(parts[1])
		}
		out := groups[class]
		out.total++
		if !isLegible(text, Legibility{}.resolve()) {
			out.both++
		}
		if !isLegible(text, Legibility{Alphabetic: -1, Dirty: DefaultDirty}) {
			out.dirty++
			t.Logf("DIRTY %s %s %q", class, parts[1], text)
		}
		groups[class] = out
	}
	for class, group := range groups {
		t.Logf("GROUP %s total=%d both=%d dirty=%d", class, group.total, group.both, group.dirty)
	}
	for _, text := range []string{"1986", "93800124", "x:=f(42);", noise, "wo¤rda wo§rdb wo¥rdc", "这是一个测试。"} {
		t.Logf("CONTROL %q both=%t dirty=%t", text, isLegible(text, Legibility{}.resolve()), isLegible(text, Legibility{Alphabetic: -1, Dirty: DefaultDirty}))
	}
}

const ocrSamples = `
READ line-0-blur 0.999962 "1986"
READ line-0-clean 0.999986 "1986"
READ line-0-distorted 0.999965 "1986"
READ line-0-faint 0.999995 "1986"
READ line-1-blur 0.999889 "93800124"
READ line-1-clean 0.999955 "93800124"
READ line-1-distorted 0.999875 "93800124"
READ line-1-faint 0.999830 "93800124"
READ line-10-blur 0.997844 "Anpenb2026"
READ line-10-clean 0.912699 "A∏pe∏b 2026"
READ line-10-distorted 0.992470 "Anpenb 2026"
READ line-10-faint 0.914096 "A∏pe∏b 2026"
READ line-11-blur 0.999574 "R&D2.0"
READ line-11-clean 0.984816 "R&D 2.0"
READ line-11-distorted 0.912341 "R&D 2.0"
READ line-11-faint 0.949828 "R&D 2.0"
READ line-12-blur 0.909473 "P-.42:1"
READ line-12-clean 0.999690 "P-42:1"
READ line-12-distorted 0.974301 "P-42:1"
READ line-12-faint 0.997712 "P-42:1"
READ line-13-blur 0.937985 "Ω = 2.7"
READ line-13-clean 0.997669 "Ω=2.7"
READ line-13-distorted 0.920211 "Ω= 2.7"
READ line-13-faint 0.998495 "Ω=2.7"
READ line-14-blur 0.718214 "1"
READ line-14-clean 0.807583 "1"
READ line-14-distorted 0.530891 "I"
READ line-14-faint 0.742495 "1"
READ line-15-blur 0.723747 "x"
READ line-15-clean 0.971416 "X"
READ line-15-distorted 0.816685 "X"
READ line-15-faint 0.722532 "X"
READ line-16-blur 0.969861 "1"
READ line-16-clean 0.998538 "1"
READ line-16-distorted 0.993449 "1"
READ line-16-faint 0.988490 "1"
READ line-17-blur 0.998921 "λ"
READ line-17-clean 0.999740 "λ"
READ line-17-distorted 0.997847 "λ"
READ line-17-faint 0.998292 "λ"
READ line-18-blur 0.992727 "A"
READ line-18-clean 0.979483 "A"
READ line-18-distorted 0.992136 "A"
READ line-18-faint 0.995449 "A"
READ line-19-blur 0.944550 "八"
READ line-19-clean 0.993389 "八"
READ line-19-distorted 0.997074 "八"
READ line-19-faint 0.930926 "八"
READ line-2-blur 0.935080 "x:=f(42);"
READ line-2-clean 0.945309 "x:=f(42);"
READ line-2-distorted 0.931184 "x:=f(42);"
READ line-2-faint 0.950710 "x:=f(42);"
READ line-3-blur 0.934802 "The words of a scanned"
READ line-3-blur 0.999768 "document"
READ line-3-clean 0.968254 "The words of a scanned document"
READ line-3-distorted 0.999431 "document"
READ line-3-distorted 0.999843 "scanned"
READ line-3-distorted 0.937933 "a"
READ line-3-distorted 0.999859 "of"
READ line-3-distorted 0.896294 "words"
READ line-3-distorted 0.999749 "The"
READ line-3-faint 0.954325 "The words of a scanned document"
READ line-4-blur 0.779378 "ΓoA po米AeHM91986"
READ line-4-clean 0.815059 "「ΓoA poKAeHNa 1986"
READ line-4-distorted 0.789339 "roA poxAeHU9 1986"
READ line-4-faint 0.793505 "ΓoA p0KAeHVA 1986"
READ line-5-blur 0.999186 "1970-01-01"
READ line-5-clean 0.999580 "1970-01-01"
READ line-5-distorted 0.998267 "1970-01-01"
READ line-5-faint 0.994876 "1970-01-01"
READ line-6-blur 0.949248 "987/65-A"
READ line-6-clean 0.998277 "987/65-A"
READ line-6-distorted 0.998179 "987/65-A"
READ line-6-faint 0.997664 "987/65-A"
READ line-7-blur 0.903890 "woxrda wo§rdb wo¥rdc"
READ line-7-clean 0.969879 "woxrda wo§rdb wo¥rdc"
READ line-7-distorted 0.970650 "wo¥rdc"
READ line-7-distorted 0.891416 "wo§rdb"
READ line-7-distorted 0.000000 ""
READ line-7-distorted 0.000000 ""
READ line-7-distorted 0.909527 "woxrda"
READ line-7-faint 0.959448 "woxrda wo§rdb wo¥rdc"
READ line-8-blur 0.726087 "年末記錄。"
READ line-8-clean 0.869313 "年末D記錄。"
READ line-8-distorted 0.829800 "年末記录。"
READ line-8-faint 0.756502 "年末刃記录。"
READ line-9-blur 0.993106 "中文，日期。"
READ line-9-clean 0.993887 "中文，日期。"
READ line-9-distorted 0.991441 "中文，日期。"
READ line-9-faint 0.983264 "中文，日期。"
READ line-noise-0 0.714337 "Ix"
READ line-noise-0 0.000000 ""
READ line-noise-0 0.505741 "1不"
READ line-noise-0 0.444797 "二八"
READ line-noise-0 0.351969 "4心"
READ line-noise-0 0.000000 ""
READ line-noise-0 0.470989 "1人N！"
READ line-noise-0 0.214979 "A"
READ line-noise-0 0.857572 "X"
READ line-noise-0 0.177800 "A"
READ line-noise-0 0.382423 "A"
READ line-noise-0 0.000000 ""
READ line-noise-0 0.902790 "八"
READ line-noise-0 0.636750 "λ"
READ line-noise-0 0.368927 "V4"
READ line-noise-0 0.540669 "1"
READ line-noise-1 0.473651 "如作公他个"
READ line-noise-1 0.253812 "点Uv"
READ line-noise-1 0.218680 "é"
READ line-noise-1 0.288329 "今"
READ line-noise-1 0.460276 "AV"
READ line-noise-1 0.198573 "Y"
READ line-noise-1 0.785931 "4"
READ line-noise-2 0.320293 "均价公人为"
READ line-noise-2 0.624617 "x"
READ line-noise-2 0.325777 "N八心Y"
READ line-noise-2 0.194655 "么"
READ line-noise-2 0.000000 ""
READ line-noise-3 0.227666 "D"
READ line-noise-3 0.158719 "位作龙"
READ line-noise-3 0.226413 "望么公"
READ line-noise-3 0.316066 "W公"
READ line-noise-3 0.144438 "0"
READ line-noise-3 0.796262 "1"
READ line-noise-3 0.000000 ""
READ line-noise-4 0.619315 "1"
READ line-noise-4 0.849109 "IIV"
READ line-noise-4 0.359826 "众行、"
READ line-noise-4 0.175043 "多分公"
READ line-noise-4 0.363914 "N"
READ line-noise-4 0.364579 "Au"
READ line-noise-4 0.696778 "A"
READ line-noise-5 0.000000 ""
READ line-noise-5 0.337595 "K公以W点N以Y"
READ line-noise-5 0.000000 ""
READ line-noise-5 0.322719 "wl"
READ line-noise-5 0.822754 "A"
SAMPLE line-0-blur exact '1986' '1986'
SAMPLE line-0-clean exact '1986' '1986'
SAMPLE line-0-distorted exact '1986' '1986'
SAMPLE line-0-faint exact '1986' '1986'
SAMPLE line-1-blur exact '93800124' '93800124'
SAMPLE line-1-clean exact '93800124' '93800124'
SAMPLE line-1-distorted exact '93800124' '93800124'
SAMPLE line-1-faint exact '93800124' '93800124'
SAMPLE line-10-blur mismatch 'Апрель 2026' 'Anpenb2026'
SAMPLE line-10-clean mismatch 'Апрель 2026' 'A∏pe∏b 2026'
SAMPLE line-10-distorted mismatch 'Апрель 2026' 'Anpenb 2026'
SAMPLE line-10-faint mismatch 'Апрель 2026' 'A∏pe∏b 2026'
SAMPLE line-11-blur mismatch 'R&D 2.0' 'R&D2.0'
SAMPLE line-11-clean exact 'R&D 2.0' 'R&D 2.0'
SAMPLE line-11-distorted exact 'R&D 2.0' 'R&D 2.0'
SAMPLE line-11-faint exact 'R&D 2.0' 'R&D 2.0'
SAMPLE line-12-blur mismatch 'P-42:1' 'P-.42:1'
SAMPLE line-12-clean exact 'P-42:1' 'P-42:1'
SAMPLE line-12-distorted exact 'P-42:1' 'P-42:1'
SAMPLE line-12-faint exact 'P-42:1' 'P-42:1'
SAMPLE line-13-blur exact 'Ω = 2.7' 'Ω = 2.7'
SAMPLE line-13-clean mismatch 'Ω = 2.7' 'Ω=2.7'
SAMPLE line-13-distorted mismatch 'Ω = 2.7' 'Ω= 2.7'
SAMPLE line-13-faint mismatch 'Ω = 2.7' 'Ω=2.7'
SAMPLE line-14-blur mismatch 'I' '1'
SAMPLE line-14-clean mismatch 'I' '1'
SAMPLE line-14-distorted exact 'I' 'I'
SAMPLE line-14-faint mismatch 'I' '1'
SAMPLE line-15-blur mismatch 'X' 'x'
SAMPLE line-15-clean exact 'X' 'X'
SAMPLE line-15-distorted exact 'X' 'X'
SAMPLE line-15-faint exact 'X' 'X'
SAMPLE line-16-blur exact '1' '1'
SAMPLE line-16-clean exact '1' '1'
SAMPLE line-16-distorted exact '1' '1'
SAMPLE line-16-faint exact '1' '1'
SAMPLE line-17-blur exact 'λ' 'λ'
SAMPLE line-17-clean exact 'λ' 'λ'
SAMPLE line-17-distorted exact 'λ' 'λ'
SAMPLE line-17-faint exact 'λ' 'λ'
SAMPLE line-18-blur exact 'A' 'A'
SAMPLE line-18-clean exact 'A' 'A'
SAMPLE line-18-distorted exact 'A' 'A'
SAMPLE line-18-faint exact 'A' 'A'
SAMPLE line-19-blur exact '八' '八'
SAMPLE line-19-clean exact '八' '八'
SAMPLE line-19-distorted exact '八' '八'
SAMPLE line-19-faint exact '八' '八'
SAMPLE line-2-blur exact 'x:=f(42);' 'x:=f(42);'
SAMPLE line-2-clean exact 'x:=f(42);' 'x:=f(42);'
SAMPLE line-2-distorted exact 'x:=f(42);' 'x:=f(42);'
SAMPLE line-2-faint exact 'x:=f(42);' 'x:=f(42);'
SAMPLE line-3-blur exact 'The words of a scanned document' 'The words of a scanned document'
SAMPLE line-3-clean exact 'The words of a scanned document' 'The words of a scanned document'
SAMPLE line-3-distorted mismatch 'The words of a scanned document' 'document scanned a of words The'
SAMPLE line-3-faint exact 'The words of a scanned document' 'The words of a scanned document'
SAMPLE line-4-blur mismatch 'Год рождения 1986' 'ΓoA po米AeHM91986'
SAMPLE line-4-clean mismatch 'Год рождения 1986' '「ΓoA poKAeHNa 1986'
SAMPLE line-4-distorted mismatch 'Год рождения 1986' 'roA poxAeHU9 1986'
SAMPLE line-4-faint mismatch 'Год рождения 1986' 'ΓoA p0KAeHVA 1986'
SAMPLE line-5-blur exact '1970-01-01' '1970-01-01'
SAMPLE line-5-clean exact '1970-01-01' '1970-01-01'
SAMPLE line-5-distorted exact '1970-01-01' '1970-01-01'
SAMPLE line-5-faint exact '1970-01-01' '1970-01-01'
SAMPLE line-6-blur exact '987/65-A' '987/65-A'
SAMPLE line-6-clean exact '987/65-A' '987/65-A'
SAMPLE line-6-distorted exact '987/65-A' '987/65-A'
SAMPLE line-6-faint exact '987/65-A' '987/65-A'
SAMPLE line-7-blur mismatch 'wo¤rda wo§rdb wo¥rdc' 'woxrda wo§rdb wo¥rdc'
SAMPLE line-7-clean mismatch 'wo¤rda wo§rdb wo¥rdc' 'woxrda wo§rdb wo¥rdc'
SAMPLE line-7-distorted mismatch 'wo¤rda wo§rdb wo¥rdc' 'wo¥rdc wo§rdb woxrda'
SAMPLE line-7-faint mismatch 'wo¤rda wo§rdb wo¥rdc' 'woxrda wo§rdb wo¥rdc'
SAMPLE line-8-blur mismatch '年末の記録。' '年末記錄。'
SAMPLE line-8-clean mismatch '年末の記録。' '年末D記錄。'
SAMPLE line-8-distorted mismatch '年末の記録。' '年末記录。'
SAMPLE line-8-faint mismatch '年末の記録。' '年末刃記录。'
SAMPLE line-9-blur exact '中文，日期。' '中文，日期。'
SAMPLE line-9-clean exact '中文，日期。' '中文，日期。'
SAMPLE line-9-distorted exact '中文，日期。' '中文，日期。'
SAMPLE line-9-faint exact '中文，日期。' '中文，日期。'
SAMPLE line-noise-0 noise '' 'Ix 1不 二八 4心 1人N！ A X A A 八 λ V4 1'
SAMPLE line-noise-1 noise '' '如作公他个 点Uv é 今 AV Y 4'
SAMPLE line-noise-2 noise '' '均价公人为 x N八心Y 么'
SAMPLE line-noise-3 noise '' 'D 位作龙 望么公 W公 0 1'
SAMPLE line-noise-4 noise '' '1 IIV 众行、 多分公 N Au A'
SAMPLE line-noise-5 noise '' 'K公以W点N以Y wl A'
`
