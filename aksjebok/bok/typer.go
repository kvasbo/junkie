package bok

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Beløp
// ---------------------------------------------------------------------------

// Belop er et kronebeløp lagret eksakt som milliontedels kroner, slik at
// pålydende etter splitt (f.eks. 0,001 kr) kan representeres uten avrunding.
type Belop int64

const belopSkala = 1_000_000

// MinsteAksjekapital etter aksjeloven § 3-1 første ledd.
const MinsteAksjekapital Belop = 30_000 * belopSkala

// Kroner lager et beløp fra hele kroner.
func Kroner(k int64) Belop { return Belop(k * belopSkala) }

// ParseBelop tolker "30000", "30 000", "0,125" og "0.125".
func ParseBelop(s string) (Belop, error) {
	r := strings.NewReplacer(" ", "", "\u00a0", "", "_", "")
	s = r.Replace(strings.TrimSpace(s))
	s = strings.Replace(s, ",", ".", 1)
	if s == "" {
		return 0, fmt.Errorf("tomt beløp")
	}
	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	heltall, des, _ := strings.Cut(s, ".")
	if heltall == "" {
		heltall = "0"
	}
	if !kunSiffer(heltall) || (des != "" && !kunSiffer(des)) {
		return 0, fmt.Errorf("ugyldig beløp %q", s)
	}
	if len(des) > 6 {
		return 0, fmt.Errorf("beløp %q har mer enn seks desimaler", s)
	}
	des += strings.Repeat("0", 6-len(des))
	h, err := strconv.ParseInt(heltall, 10, 64)
	if err != nil || h > (1<<63-1)/belopSkala-1 {
		return 0, fmt.Errorf("beløp %q er for stort", s)
	}
	d, _ := strconv.ParseInt(des, 10, 64)
	v := h*belopSkala + d
	if neg {
		v = -v
	}
	return Belop(v), nil
}

func kunSiffer(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// String gir maskinlesbar form med punktum og uten unødvendige nuller.
func (b Belop) String() string {
	v := int64(b)
	fortegn := ""
	if v < 0 {
		fortegn = "-"
		v = -v
	}
	h, d := v/belopSkala, v%belopSkala
	if d == 0 {
		return fmt.Sprintf("%s%d", fortegn, h)
	}
	ds := strings.TrimRight(fmt.Sprintf("%06d", d), "0")
	return fmt.Sprintf("%s%d.%s", fortegn, h, ds)
}

// Visning gir norsk visning: "30 000,00".
func (b Belop) Visning() string {
	v := int64(b)
	fortegn := ""
	if v < 0 {
		fortegn = "-"
		v = -v
	}
	h, d := v/belopSkala, v%belopSkala
	ds := strings.TrimRight(fmt.Sprintf("%06d", d), "0")
	for len(ds) < 2 {
		ds += "0"
	}
	return fortegn + tusenskille(h) + "," + ds
}

func tusenskille(n int64) string {
	s := strconv.FormatInt(n, 10)
	var ut []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			ut = append(ut, ' ')
		}
		ut = append(ut, c)
	}
	return string(ut)
}

// MarshalJSON skriver beløpet som et eksakt JSON-tall.
func (b Belop) MarshalJSON() ([]byte, error) { return []byte(b.String()), nil }

// UnmarshalJSON godtar både tall og streng.
func (b *Belop) UnmarshalJSON(data []byte) error {
	s := string(bytes.TrimSpace(data))
	if s == "null" {
		*b = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
	}
	if strings.ContainsAny(s, "eE") {
		return fmt.Errorf("beløp %q: eksponentnotasjon støttes ikke", s)
	}
	v, err := ParseBelop(s)
	if err != nil {
		return err
	}
	*b = v
	return nil
}

// Gange multipliserer med et antall aksjer og feiler ved overflyt.
func (b Belop) Gange(n int64) (Belop, error) {
	r := new(big.Int).Mul(big.NewInt(int64(b)), big.NewInt(n))
	if !r.IsInt64() {
		return 0, fmt.Errorf("beløpet blir for stort")
	}
	return Belop(r.Int64()), nil
}

// mustGange brukes der overflyt allerede er utelukket.
func (b Belop) mustGange(n int64) Belop {
	v, err := b.Gange(n)
	if err != nil {
		panic(err)
	}
	return v
}

// ---------------------------------------------------------------------------
// Dato
// ---------------------------------------------------------------------------

// Dato er en kalenderdato uten klokkeslett (ÅÅÅÅ-MM-DD).
type Dato struct{ time.Time }

const datoFormat = "2006-01-02"

// ParseDato tolker ÅÅÅÅ-MM-DD eller DD.MM.ÅÅÅÅ.
func ParseDato(s string) (Dato, error) {
	s = strings.TrimSpace(s)
	for _, f := range []string{datoFormat, "02.01.2006", "2.1.2006"} {
		if t, err := time.Parse(f, s); err == nil {
			return Dato{t}, nil
		}
	}
	return Dato{}, fmt.Errorf("ugyldig dato %q (bruk ÅÅÅÅ-MM-DD)", s)
}

// NyDato lager en dato.
func NyDato(aar int, mnd time.Month, dag int) Dato {
	return Dato{time.Date(aar, mnd, dag, 0, 0, 0, 0, time.UTC)}
}

// IDag gir dagens dato.
func IDag() Dato {
	n := time.Now()
	return NyDato(n.Year(), n.Month(), n.Day())
}

func (d Dato) String() string {
	if d.IsZero() {
		return ""
	}
	return d.Format(datoFormat)
}

// Norsk gir DD.MM.ÅÅÅÅ.
func (d Dato) Norsk() string {
	if d.IsZero() {
		return "-"
	}
	return d.Format("02.01.2006")
}

func (d Dato) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.String())
}

func (d *Dato) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*d = Dato{}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s == "" {
		*d = Dato{}
		return nil
	}
	v, err := ParseDato(s)
	if err != nil {
		return err
	}
	*d = v
	return nil
}

// Foer og Etter sammenligner datoer.
func (d Dato) Foer(o Dato) bool  { return d.Before(o.Time) }
func (d Dato) Etter(o Dato) bool { return d.After(o.Time) }

// PlussMaaneder legger til måneder etter vanlig fristberegning
// (domstolloven § 148): fristen løper ut på dagen med samme tall i
// sluttmåneden, eller siste dag i måneden om den ikke har en slik dag.
func (d Dato) PlussMaaneder(n int) Dato {
	aar, mnd, dag := d.Date()
	forste := time.Date(aar, mnd+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	sist := forste.AddDate(0, 1, -1).Day()
	if dag > sist {
		dag = sist
	}
	return NyDato(forste.Year(), forste.Month(), dag)
}

// PlussDager legger til dager.
func (d Dato) PlussDager(n int) Dato { return Dato{d.AddDate(0, 0, n)} }

// ---------------------------------------------------------------------------
// Aksjenumre
// ---------------------------------------------------------------------------

// Intervall er et sammenhengende sett aksjenumre, begge ender inkludert.
type Intervall struct{ Fra, Til int64 }

func (i Intervall) Antall() int64 { return i.Til - i.Fra + 1 }

func (i Intervall) String() string {
	if i.Fra == i.Til {
		return strconv.FormatInt(i.Fra, 10)
	}
	return fmt.Sprintf("%d-%d", i.Fra, i.Til)
}

// Aksjenumre er en sortert liste av ikke-overlappende intervaller.
// I JSON skrives den som streng, f.eks. "1-100, 151-200".
type Aksjenumre []Intervall

// ParseAksjenumre tolker "1-100, 150, 201-250".
func ParseAksjenumre(s string) (Aksjenumre, error) {
	var ut Aksjenumre
	for _, del := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		del = strings.TrimSpace(del)
		if del == "" {
			continue
		}
		a, b, erIntervall := strings.Cut(del, "-")
		fra, err := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("ugyldig aksjenummer %q", del)
		}
		til := fra
		if erIntervall {
			til, err = strconv.ParseInt(strings.TrimSpace(b), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("ugyldig aksjenummer %q", del)
			}
		}
		if fra < 1 || til < fra {
			return nil, fmt.Errorf("ugyldig intervall %q", del)
		}
		ut = append(ut, Intervall{fra, til})
	}
	return ut.normaliser()
}

// normaliser sorterer og slår sammen tilstøtende intervaller. Overlapp er feil.
func (a Aksjenumre) normaliser() (Aksjenumre, error) {
	if len(a) == 0 {
		return nil, nil
	}
	k := append(Aksjenumre(nil), a...)
	sort.Slice(k, func(i, j int) bool { return k[i].Fra < k[j].Fra })
	ut := Aksjenumre{k[0]}
	for _, iv := range k[1:] {
		siste := &ut[len(ut)-1]
		switch {
		case iv.Fra <= siste.Til:
			return nil, fmt.Errorf("aksje %d er oppgitt mer enn én gang", iv.Fra)
		case iv.Fra == siste.Til+1:
			siste.Til = iv.Til
		default:
			ut = append(ut, iv)
		}
	}
	return ut, nil
}

func (a Aksjenumre) Antall() int64 {
	var n int64
	for _, iv := range a {
		n += iv.Antall()
	}
	return n
}

func (a Aksjenumre) String() string {
	deler := make([]string, len(a))
	for i, iv := range a {
		deler[i] = iv.String()
	}
	return strings.Join(deler, ", ")
}

func (a Aksjenumre) IsZero() bool { return len(a) == 0 }

func (a Aksjenumre) MarshalJSON() ([]byte, error) { return json.Marshal(a.String()) }

func (a *Aksjenumre) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("aksjenumre skal skrives som streng, f.eks. \"1-100, 150\"")
	}
	v, err := ParseAksjenumre(s)
	if err != nil {
		return err
	}
	*a = v
	return nil
}

// ---------------------------------------------------------------------------
// Organisasjonsnummer
// ---------------------------------------------------------------------------

// GyldigOrgnr sjekker kontrollsifferet (modulus 11) i et norsk
// organisasjonsnummer.
func GyldigOrgnr(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) != 9 || !kunSiffer(s) {
		return false
	}
	vekter := []int{3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i, v := range vekter {
		sum += int(s[i]-'0') * v
	}
	k := 11 - sum%11
	if k == 11 {
		k = 0
	}
	if k == 10 {
		return false
	}
	return int(s[8]-'0') == k
}
