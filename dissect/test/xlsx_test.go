package test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/xuri/excelize/v2"
)

// writeMatchXLSX reads a match folder of the given fixtures and writes it through
// WriteExcel, then reopens the bytes as a caller would.
func writeMatchXLSX(t *testing.T, files map[string]string) *excelize.File {
	t.Helper()
	in := map[string][]byte{}
	for name, path := range files {
		in[name] = readFixture(t, path)
	}
	m, err := dissect.NewMatchReader(matchFolder(t, in))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := m.WriteExcel(&buf); err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	return x
}

// tableRows returns the rows of the sheet's first "Statistics" table as header -> value maps keyed by player.
func statsTable(t *testing.T, x *excelize.File, sheet string) (header []string, byPlayer map[string][]string) {
	t.Helper()
	rows, err := x.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	byPlayer = map[string][]string{}
	// row 0 is the "Statistics" heading, row 1 the header, then one row per player until a blank row.
	header = rows[1]
	for _, r := range rows[2:] {
		if len(r) == 0 || r[0] == "" {
			break
		}
		byPlayer[r[0]] = r
	}
	return
}

func damageCell(t *testing.T, header, row []string, lastColumn string) (string, bool) {
	t.Helper()
	i := -1
	for j, h := range header {
		if h == "Damage taken" {
			i = j
		}
	}
	if i < 1 {
		t.Fatalf("no Damage taken header: %v", header)
	}
	if header[i-1] != lastColumn {
		t.Fatalf("Damage taken follows %q, want %q: %v", header[i-1], lastColumn, header)
	}
	if i >= len(row) {
		return "", false
	}
	return row[i], row[i] != ""
}

func TestWriteExcel_DamageTakenColumn(t *testing.T) {
	x := writeMatchXLSX(t, map[string]string{"R01.rec": earlyPlant, "R02.rec": solidSnake})
	wantRound := []map[string]int{
		{"NickB2A": 150, "WifiIsDown": 0, "RYCEEEEEEEEEEEE": 40},
		{"NickB2A": 110, "WifiIsDown": 0, "RYCEEEEEEEEEEEE": 110},
	}
	for i, want := range wantRound {
		sheet := "Round " + strconv.Itoa(i+1)
		header, rows := statsTable(t, x, sheet)
		for user, w := range want {
			got, ok := damageCell(t, header, rows[user], "Operator")
			if !ok || got != strconv.Itoa(w) {
				t.Errorf("%s %s: damage cell = %q (present %v), want %d", sheet, user, got, ok, w)
			}
		}
	}
	header, rows := statsTable(t, x, "Match")
	for user, w := range map[string]int{"NickB2A": 260, "WifiIsDown": 0, "RYCEEEEEEEEEEEE": 150} {
		got, ok := damageCell(t, header, rows[user], "Headshots")
		if !ok || got != strconv.Itoa(w) {
			t.Errorf("Match %s: damage cell = %q (present %v), want %d", user, got, ok, w)
		}
	}
}

func TestWriteExcel_DamageTakenEmptyWithoutHealth(t *testing.T) {
	files := map[string]string{}
	paths, _ := filepath.Glob(filepath.Join("data", "replays", "valid", "Y8S2", "*.rec"))
	if len(paths) == 0 {
		t.Fatal("no Y8S2 fixtures")
	}
	for _, p := range paths[:1] {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
		files["R01.rec"] = p
	}
	x := writeMatchXLSX(t, files)
	for _, sheet := range []string{"Round 1", "Match"} {
		header, rows := statsTable(t, x, sheet)
		if len(rows) == 0 {
			t.Fatalf("%s: no player rows", sheet)
		}
		for user, row := range rows {
			if got, ok := damageCell(t, header, row, lastCol(sheet)); ok {
				t.Errorf("%s %s: damage cell = %q, want empty", sheet, user, got)
			}
		}
	}
}

// lastCol is the header the Damage taken column must directly follow on each sheet.
func lastCol(sheet string) string {
	if sheet == "Match" {
		return "Headshots"
	}
	return "Operator"
}

// The Trades table keeps one blank spacer column after the player table, so the two tables
// stay separate ranges in a spreadsheet (rev-72 F1).
func TestWriteExcel_TradesKeepsSpacerColumn(t *testing.T) {
	x := writeMatchXLSX(t, map[string]string{"R01.rec": earlyPlant, "R02.rec": solidSnake})
	for _, sheet := range []string{"Round 1", "Round 2"} {
		j2, _ := x.GetCellValue(sheet, "J2")
		k1, _ := x.GetCellValue(sheet, "K1")
		k2, _ := x.GetCellValue(sheet, "K2")
		l1, _ := x.GetCellValue(sheet, "L1")
		if j2 != "Damage taken" || k1 != "" || k2 != "" || l1 != "Trades" {
			t.Errorf("%s: J2=%q K1=%q K2=%q L1=%q, want Damage taken, blank spacer column K, Trades at L1", sheet, j2, k1, k2, l1)
		}
	}
}

// Trade rows return to column L, so column K stays blank on every row of a match that has
// trades (the Y8S2 fixtures do; rev-72 round 2 F2).
func TestWriteExcel_TradeRowsKeepSpacerColumn(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join("data", "replays", "valid", "Y8S2", "*.rec"))
	if len(paths) == 0 {
		t.Fatal("no Y8S2 fixtures")
	}
	files := map[string]string{}
	for i, p := range paths {
		files[fmt.Sprintf("R%02d.rec", i+1)] = p
	}
	x := writeMatchXLSX(t, files)
	tradeRows := 0
	for i := range paths {
		sheet := "Round " + strconv.Itoa(i+1)
		rows, err := x.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		for r, row := range rows {
			if len(row) > 10 && row[10] != "" {
				t.Errorf("%s row %d: column K = %q, want blank", sheet, r+1, row[10])
			}
			if r >= 2 && len(row) > 11 && row[11] != "" {
				tradeRows++
			}
		}
	}
	if tradeRows == 0 {
		t.Fatal("no trade rows in the Y8S2 match; the test needs a match with trades")
	}
}
