package bok

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func d(s string) Dato {
	v, err := ParseDato(s)
	if err != nil {
		panic(err)
	}
	return v
}

func nr(s string) Aksjenumre {
	v, err := ParseAksjenumre(s)
	if err != nil {
		panic(err)
	}
	return v
}

// grunnbok: AS med 30 000 aksjer à 1 kr; Ola 20 000 (1-20000), Kari 10 000 (20001-30000).
func grunnbok(t *testing.T, vedtekter Vedtekter) *Aksjebok {
	t.Helper()
	b := Ny("Testselskap AS", "999999999")
	for _, a := range []Aksjeeier{
		{ID: "ola", Type: TypePerson, Navn: "Ola Nordmann", Fodselsdato: d("1980-01-01"), Adresse: "Storgata 1, 0155 Oslo", DigitalAdresse: "ola@example.no"},
		{ID: "kari", Type: TypePerson, Navn: "Kari Nordmann", Fodselsdato: d("1982-02-02"), Adresse: "Storgata 1, 0155 Oslo", DigitalAdresse: "kari@example.no"},
		{ID: "invest", Type: TypeSelskap, Navn: "Invest AS", Orgnr: "999999999", Adresse: "Kaia 2, 5003 Bergen", DigitalAdresse: "post@invest.example"},
		{ID: "per", Type: TypePerson, Navn: "Per Hansen", Fodselsdato: d("1990-03-03"), Adresse: "Vei 3, 7010 Trondheim", DigitalAdresse: "per@example.no"},
	} {
		if err := b.LeggTilAksjeeier(a); err != nil {
			t.Fatal(err)
		}
	}
	mustLeggTil(t, b, Transaksjon{Type: TStiftelse, Dato: d("2025-01-10"), Stiftelse: &Stiftelse{
		Palydende: Kroner(1),
		Vedtekter: vedtekter,
		Tegninger: []Tegning{{Aksjeeier: "ola", Antall: 20000}, {Aksjeeier: "kari", Antall: 10000}},
	}})
	return b
}

func fri() Vedtekter {
	return Vedtekter{SamtykkeKreves: Bool(false), Forkjopsrett: Bool(false)}
}

func mustLeggTil(t *testing.T, b *Aksjebok, tx Transaksjon) []Funn {
	t.Helper()
	_, funn, err := b.LeggTil(tx)
	if err != nil {
		t.Fatalf("uventet feil: %v", err)
	}
	return funn
}

func forventFeil(t *testing.T, b *Aksjebok, tx Transaksjon, hjemmel string) {
	t.Helper()
	n := len(b.Transaksjoner)
	_, _, err := b.LeggTil(tx)
	if err == nil {
		t.Fatalf("forventet feil med hjemmel %q, fikk ingen", hjemmel)
	}
	if hjemmel != "" {
		var rb *Regelbrudd
		if !errors.As(err, &rb) || !strings.Contains(rb.Hjemmel, hjemmel) {
			t.Fatalf("forventet hjemmel %q, fikk: %v", hjemmel, err)
		}
	}
	if len(b.Transaksjoner) != n {
		t.Fatal("transaksjonen ble ført selv om den feilet")
	}
}

func tilstand(t *testing.T, b *Aksjebok) *Tilstand {
	t.Helper()
	s, err := b.Tilstand(Dato{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBelop(t *testing.T) {
	for inn, ut := range map[string]string{"30000": "30000", "30 000,50": "30000.5", "0.125": "0.125", "1,000001": "1.000001"} {
		b, err := ParseBelop(inn)
		if err != nil || b.String() != ut {
			t.Errorf("%q: fikk %q, %v", inn, b.String(), err)
		}
	}
	if _, err := ParseBelop("0,0000001"); err == nil {
		t.Error("forventet feil for sju desimaler")
	}
	if v := Kroner(1234567).Visning(); v != "1 234 567,00" {
		t.Errorf("visning: %q", v)
	}
}

func TestFrister(t *testing.T) {
	if got := d("2026-12-31").PlussMaaneder(2); got != d("2027-02-28") {
		t.Errorf("31.12 + 2 mnd = %s", got)
	}
	if got := d("2026-01-15").PlussMaaneder(3); got != d("2026-04-15") {
		t.Errorf("15.01 + 3 mnd = %s", got)
	}
}

func TestOrgnr(t *testing.T) {
	if !GyldigOrgnr("999999999") {
		t.Error("999999999 skal være gyldig")
	}
	if GyldigOrgnr("999999998") {
		t.Error("999999998 skal være ugyldig")
	}
}

func TestAksjenumre(t *testing.T) {
	a := nr("5, 1-3, 4")
	if a.String() != "1-5" || a.Antall() != 5 {
		t.Errorf("fikk %s", a)
	}
	if _, err := ParseAksjenumre("1-10, 5"); err == nil {
		t.Error("overlapp skal gi feil")
	}
}

func TestStiftelseMinstekapital(t *testing.T) {
	b := Ny("X AS", "999999999")
	_ = b.LeggTilAksjeeier(Aksjeeier{ID: "a", Type: TypePerson, Navn: "A"})
	forventFeil(t, b, Transaksjon{Type: TStiftelse, Dato: d("2025-01-01"), Stiftelse: &Stiftelse{
		Palydende: Kroner(1), Tegninger: []Tegning{{Aksjeeier: "a", Antall: 29999}},
	}}, "§ 3-1")
	forventFeil(t, b, Transaksjon{Type: TStiftelse, Dato: d("2025-01-01"), Stiftelse: &Stiftelse{
		Palydende: Kroner(100), Tegninger: []Tegning{{Aksjeeier: "a", Antall: 300, Kurs: Kroner(50)}},
	}}, "§ 2-12")
	forventFeil(t, b, Transaksjon{Type: TStiftelse, Dato: d("2025-01-01"), Stiftelse: &Stiftelse{
		Palydende: Kroner(100), Tegninger: []Tegning{{Aksjeeier: SelskapetID, Antall: 300}},
	}}, "§ 9-1")
	mustLeggTil(t, b, Transaksjon{Type: TStiftelse, Dato: d("2025-01-01"), Stiftelse: &Stiftelse{
		Palydende: Kroner(100), Tegninger: []Tegning{{Aksjeeier: "a", Antall: 300}},
	}})
	s := tilstand(t, b)
	if s.Aksjekapital() != Kroner(30000) {
		t.Errorf("kapital %s", s.Aksjekapital().Visning())
	}
}

func TestOverdragelseSamtykkeOgForkjopsrett(t *testing.T) {
	b := grunnbok(t, Vedtekter{}) // lovens standard: samtykke og forkjøpsrett
	base := Overdragelse{Fra: "ola", Til: "per", Aksjer: nr("1-1000"), Avtaledato: d("2025-03-01"), Meldt: d("2025-03-02")}

	o := base
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-03-10"), Overdragelse: &o}, "§ 4-15")

	o = base
	o.Samtykke = &Samtykke{Status: SamtykkeGitt, Dato: d("2025-03-05")}
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-03-10"), Overdragelse: &o}, "§ 4-19")

	o = base
	o.Samtykke = &Samtykke{Status: SamtykkeGitt, Dato: d("2025-03-05")}
	o.Forkjopsrett = &Forkjopsrett{Status: ForkjopUtlopt}
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-04-10"), Overdragelse: &o}, "§ 4-23")

	o = base
	o.Samtykke = &Samtykke{Status: SamtykkeAnsettGitt}
	o.Forkjopsrett = &Forkjopsrett{Status: ForkjopFrafalt}
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-04-10"), Overdragelse: &o}, "§ 4-16")

	o = base
	o.Samtykke = &Samtykke{Status: SamtykkeNektet}
	o.Forkjopsrett = &Forkjopsrett{Status: ForkjopFrafalt}
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-05-10"), Overdragelse: &o}, "§ 4-7")

	o = base
	o.Samtykke = &Samtykke{Status: SamtykkeAnsettGitt}
	o.Forkjopsrett = &Forkjopsrett{Status: ForkjopUtlopt}
	mustLeggTil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-05-02"), Overdragelse: &o})

	s := tilstand(t, b)
	if s.Beholdning("per", "") != 1000 || s.Beholdning("ola", "") != 19000 {
		t.Errorf("feil beholdning: per %d, ola %d", s.Beholdning("per", ""), s.Beholdning("ola", ""))
	}
}

func TestOverdragelseFeilEier(t *testing.T) {
	b := grunnbok(t, fri())
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-02-01"), Overdragelse: &Overdragelse{
		Fra: "ola", Til: "per", Aksjer: nr("19990-20010"),
	}}, "")
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-02-01"), Overdragelse: &Overdragelse{
		Fra: "ola", Til: "per", Aksjer: nr("30001"),
	}}, "")
	// Tilbakedatering er ikke lov.
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2024-02-01"), Overdragelse: &Overdragelse{
		Fra: "ola", Til: "per", Aksjer: nr("1"),
	}}, "")
}

func TestEmisjonFortrinnsrett(t *testing.T) {
	b := grunnbok(t, fri())
	e := func() *Emisjon {
		return &Emisjon{Beslutningsdato: d("2025-06-01"), Tegningsfrist: d("2025-06-20"), Kurs: Kroner(10),
			Tegninger: []Tegning{{Aksjeeier: "per", Antall: 3000}}}
	}
	forventFeil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-07-01"), Emisjon: e()}, "§ 10-4")

	x := e()
	x.Kurs = Belop(belopSkala / 2)
	x.FortrinnsrettFraveket = true
	forventFeil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-07-01"), Emisjon: x}, "§ 10-12")

	x = e()
	x.FortrinnsrettFraveket = true
	x.Tegningsfrist = d("2025-09-02")
	forventFeil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-10-01"), Emisjon: x}, "§ 10-1")

	x = e()
	x.FortrinnsrettFraveket = true
	mustLeggTil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-07-01"), Emisjon: x})
	if got := b.Transaksjoner[1].Emisjon.Tegninger[0].Aksjer.String(); got != "30001-33000" {
		t.Errorf("nye aksjenumre: %s", got)
	}

	// Forholdsmessig emisjon blant eksisterende eiere gir ingen advarsel.
	funn := mustLeggTil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-08-01"), Emisjon: &Emisjon{
		Beslutningsdato: d("2025-07-15"), Kurs: Kroner(10),
		Tegninger: []Tegning{{Aksjeeier: "ola", Antall: 2000}, {Aksjeeier: "kari", Antall: 1000}, {Aksjeeier: "per", Antall: 300}},
	}})
	for _, f := range funn {
		if f.Alvor == Advarsel {
			t.Errorf("uventet advarsel: %s", f)
		}
	}
	// Skjev fordeling gir advarsel (kan være overtegning etter § 10-4 tredje ledd).
	funn = mustLeggTil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-09-01"), Emisjon: &Emisjon{
		Beslutningsdato: d("2025-08-15"), Kurs: Kroner(10),
		Tegninger: []Tegning{{Aksjeeier: "kari", Antall: 3000}},
	}})
	if len(funn) == 0 || !strings.Contains(funn[0].Hjemmel, "§ 10-4") {
		t.Errorf("forventet advarsel om § 10-4, fikk %v", funn)
	}
}

func TestStyrefullmakt(t *testing.T) {
	b := grunnbok(t, fri())
	forventFeil(t, b, Transaksjon{Type: TFullmakt, Dato: d("2025-02-01"), Fullmakt: &Fullmakt{
		ID: "F1", Type: FullmaktKapitalforhoyelse, Beslutningsdato: d("2025-01-20"), Utloper: d("2026-01-20"), MaksPalydende: Kroner(15001),
	}}, "§ 10-14")
	forventFeil(t, b, Transaksjon{Type: TFullmakt, Dato: d("2025-02-01"), Fullmakt: &Fullmakt{
		ID: "F1", Type: FullmaktKapitalforhoyelse, Beslutningsdato: d("2025-01-20"), Utloper: d("2027-01-21"), MaksPalydende: Kroner(1000),
	}}, "§ 10-14")
	mustLeggTil(t, b, Transaksjon{Type: TFullmakt, Dato: d("2025-02-01"), Fullmakt: &Fullmakt{
		ID: "F1", Type: FullmaktKapitalforhoyelse, Beslutningsdato: d("2025-01-20"), Utloper: d("2027-01-20"), MaksPalydende: Kroner(5000),
	}})
	e := &Emisjon{Beslutningsdato: d("2025-03-01"), Fullmakt: "F1", Kurs: Kroner(5), FortrinnsrettFraveket: true,
		Tegninger: []Tegning{{Aksjeeier: "per", Antall: 1000}}}
	forventFeil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-03-10"), Emisjon: e}, "§ 10-14 annet ledd nr. 3")
	e = &Emisjon{Beslutningsdato: d("2025-03-01"), Fullmakt: "F1", Kurs: Kroner(5),
		Tegninger: []Tegning{{Aksjeeier: "ola", Antall: 6000}}}
	forventFeil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-03-10"), Emisjon: e}, "§ 10-14 annet ledd nr. 1")
	e.Tegninger[0].Antall = 5000
	mustLeggTil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-03-10"), Emisjon: e})
}

func TestFondsemisjon(t *testing.T) {
	b := grunnbok(t, fri())
	forventFeil(t, b, Transaksjon{Type: TFondsemisjon, Dato: d("2025-03-01"), Fondsemisjon: &Fondsemisjon{
		Beslutningsdato: d("2025-02-01"), NyeAksjer: &Forhold{Nye: 1, Per: 3000},
	}}, "§ 10-23")
	mustLeggTil(t, b, Transaksjon{Type: TFondsemisjon, Dato: d("2025-03-01"), Fondsemisjon: &Fondsemisjon{
		Beslutningsdato: d("2025-02-01"), NyeAksjer: &Forhold{Nye: 1, Per: 2},
	}})
	s := tilstand(t, b)
	if s.Beholdning("ola", "") != 30000 || s.Beholdning("kari", "") != 15000 {
		t.Errorf("feil tildeling: ola %d kari %d", s.Beholdning("ola", ""), s.Beholdning("kari", ""))
	}
	mustLeggTil(t, b, Transaksjon{Type: TFondsemisjon, Dato: d("2025-04-01"), Fondsemisjon: &Fondsemisjon{
		Beslutningsdato: d("2025-03-15"), NyPalydende: Kroner(2),
	}})
	if k := tilstand(t, b).Aksjekapital(); k != Kroner(90000) {
		t.Errorf("kapital %s", k.Visning())
	}
}

func TestSplittOgSpleis(t *testing.T) {
	b := grunnbok(t, fri())
	mustLeggTil(t, b, Transaksjon{Type: TPant, Dato: d("2025-02-01"), Pant: &Pantsettelse{
		ID: "P1", Eier: "kari", Aksjer: nr("20001-20010"), Panthaver: Panthaver{Navn: "Banken ASA", Adresse: "Bankveien 1"},
	}})
	mustLeggTil(t, b, Transaksjon{Type: TSplitt, Dato: d("2025-03-01"), Splitt: &Splitt{Beslutningsdato: d("2025-02-15"), Faktor: 10}})
	s := tilstand(t, b)
	if s.Palydende != Belop(belopSkala/10) || s.AntallAksjer() != 300000 || s.Aksjekapital() != Kroner(30000) {
		t.Fatalf("splitt: pålydende %s, antall %d", s.Palydende, s.AntallAksjer())
	}
	o, _ := b.Oversikt(Dato{}, false)
	if len(o.Pant) != 1 || o.Pant[0].Aksjer.String() != "200001-200100" {
		t.Errorf("pantet fulgte ikke splitten: %+v", o.Pant)
	}
	// Overdragelse som gir en post som ikke går opp i 10.
	mustLeggTil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-04-01"), Overdragelse: &Overdragelse{
		Fra: "ola", Til: "per", Aksjer: nr("1-5"),
	}})
	forventFeil(t, b, Transaksjon{Type: TSpleis, Dato: d("2025-05-01"), Splitt: &Splitt{Beslutningsdato: d("2025-04-15"), Faktor: 10}}, "")
	mustLeggTil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-04-02"), Overdragelse: &Overdragelse{
		Fra: "ola", Til: "per", Aksjer: nr("6-10"),
	}})
	mustLeggTil(t, b, Transaksjon{Type: TSpleis, Dato: d("2025-05-01"), Splitt: &Splitt{Beslutningsdato: d("2025-04-15"), Faktor: 10}})
	s = tilstand(t, b)
	if s.Palydende != Kroner(1) || s.Beholdning("per", "") != 1 || s.Beholdning("ola", "") != 19999 {
		t.Errorf("spleis: pålydende %s, per %d, ola %d", s.Palydende, s.Beholdning("per", ""), s.Beholdning("ola", ""))
	}
}

func TestNedsetting(t *testing.T) {
	b := grunnbok(t, fri())
	forventFeil(t, b, Transaksjon{Type: TNedsetting, Dato: d("2025-03-01"), Nedsetting: &Nedsetting{
		Beslutningsdato: d("2025-02-01"), Formal: FormalDekningTap, NyPalydende: Belop(belopSkala / 2),
	}}, "§ 3-1")
	mustLeggTil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-03-01"), Emisjon: &Emisjon{
		Beslutningsdato: d("2025-02-01"), Kurs: Kroner(1), Tegninger: []Tegning{{Aksjeeier: "ola", Antall: 20000}, {Aksjeeier: "kari", Antall: 10000}},
	}})
	forventFeil(t, b, Transaksjon{Type: TNedsetting, Dato: d("2025-04-01"), Nedsetting: &Nedsetting{
		Beslutningsdato: d("2025-03-15"), Formal: FormalUtdeling, Aksjer: nr("20001-30000"),
	}}, "§ 12-6")
	mustLeggTil(t, b, Transaksjon{Type: TNedsetting, Dato: d("2025-05-15"), Nedsetting: &Nedsetting{
		Beslutningsdato: d("2025-03-15"), Formal: FormalUtdeling, Aksjer: nr("20001-30000"), UtdelingPerAksje: Kroner(5),
	}})
	s := tilstand(t, b)
	if s.Beholdning("kari", "") != 10000 || s.AntallAksjer() != 50000 {
		t.Errorf("etter innløsning: kari %d, antall %d", s.Beholdning("kari", ""), s.AntallAksjer())
	}
}

func TestEgneAksjer(t *testing.T) {
	b := grunnbok(t, fri())
	o := func() *Overdragelse {
		return &Overdragelse{Fra: "kari", Til: SelskapetID, Aksjer: nr("20001-20100"), VederlagPerAksje: Kroner(10)}
	}
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-03-01"), Overdragelse: o()}, "§ 9-4")
	// Kapitalen er 30 000, så ethvert erverv etter fullmakt bryter § 9-2.
	mustLeggTil(t, b, Transaksjon{Type: TFullmakt, Dato: d("2025-02-01"), Fullmakt: &Fullmakt{
		ID: "E1", Type: FullmaktEgneAksjer, Beslutningsdato: d("2025-01-20"), Utloper: d("2026-01-20"),
		MaksPalydende: Kroner(5000), MinPris: Kroner(1), MaksPris: Kroner(20),
	}})
	x := o()
	x.Fullmakt = "E1"
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-03-01"), Overdragelse: x}, "§ 9-2")

	mustLeggTil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-03-01"), Emisjon: &Emisjon{
		Beslutningsdato: d("2025-02-15"), Kurs: Kroner(1), Tegninger: []Tegning{{Aksjeeier: "ola", Antall: 20000}, {Aksjeeier: "kari", Antall: 10000}},
	}})
	x = o()
	x.Fullmakt = "E1"
	x.VederlagPerAksje = Kroner(25)
	forventFeil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-03-02"), Overdragelse: x}, "§ 9-4")
	x = o()
	x.Fullmakt = "E1"
	mustLeggTil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-03-02"), Overdragelse: x})

	// Selskapet kan ikke tegne egne aksjer.
	forventFeil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-04-01"), Emisjon: &Emisjon{
		Beslutningsdato: d("2025-03-15"), Kurs: Kroner(1), FortrinnsrettFraveket: true, Tegninger: []Tegning{{Aksjeeier: SelskapetID, Antall: 10}},
	}}, "§ 9-1")

	mustLeggTil(t, b, Transaksjon{Type: TNedsetting, Dato: d("2025-05-15"), Nedsetting: &Nedsetting{
		Beslutningsdato: d("2025-03-20"), Formal: FormalSlettEgne, Aksjer: nr("20001-20100"),
	}})
	if n := tilstand(t, b).EgneAksjer(); n != 0 {
		t.Errorf("egne aksjer etter sletting: %d", n)
	}
}

func TestPantForbudt(t *testing.T) {
	v := fri()
	v.PantTillatt = Bool(false)
	b := grunnbok(t, v)
	forventFeil(t, b, Transaksjon{Type: TPant, Dato: d("2025-02-01"), Pant: &Pantsettelse{
		ID: "P1", Eier: "ola", Aksjer: nr("1-10"), Panthaver: Panthaver{Navn: "Bank"},
	}}, "§ 4-8")
}

func TestAksjeklasser(t *testing.T) {
	v := fri()
	v.Aksjeklasser = []Aksjeklasse{{Kode: "A"}, {Kode: "B", UtenStemmerett: true}}
	v.FortrinnsrettInnenKlasse = true
	b := Ny("Klasse AS", "999999999")
	_ = b.LeggTilAksjeeier(Aksjeeier{ID: "a", Type: TypePerson, Navn: "A"})
	_ = b.LeggTilAksjeeier(Aksjeeier{ID: "b", Type: TypePerson, Navn: "B"})
	forventFeil(t, b, Transaksjon{Type: TStiftelse, Dato: d("2025-01-01"), Stiftelse: &Stiftelse{
		Palydende: Kroner(1), Vedtekter: v, Tegninger: []Tegning{{Aksjeeier: "a", Antall: 30000}},
	}}, "§ 4-1")
	mustLeggTil(t, b, Transaksjon{Type: TStiftelse, Dato: d("2025-01-01"), Stiftelse: &Stiftelse{
		Palydende: Kroner(1), Vedtekter: v, Tegninger: []Tegning{{Aksjeeier: "a", Antall: 20000, Klasse: "A"}, {Aksjeeier: "b", Antall: 10000, Klasse: "B"}},
	}})
	// b har ikke A-aksjer og dermed ikke fortrinnsrett i klasse A.
	forventFeil(t, b, Transaksjon{Type: TEmisjon, Dato: d("2025-02-01"), Emisjon: &Emisjon{
		Beslutningsdato: d("2025-01-15"), Kurs: Kroner(1), Klasse: "A", Tegninger: []Tegning{{Aksjeeier: "b", Antall: 100}},
	}}, "§ 10-4")
	forventFeil(t, b, Transaksjon{Type: TKlassebytte, Dato: d("2025-02-01"), Klassebytte: &Klassebytte{Aksjer: nr("1-10"), TilKlasse: "B"}}, "§ 4-1 annet ledd")
	o, _ := b.Oversikt(Dato{}, false)
	for _, l := range o.Aksjeeiere {
		if l.Aksjeeier.ID == "a" && l.Stemmer != 100 {
			t.Errorf("A skal ha alle stemmene, har %.2f", l.Stemmer)
		}
	}
}

func TestJSONRundtur(t *testing.T) {
	b := grunnbok(t, Vedtekter{})
	mustLeggTil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-02-01"), Overdragelse: &Overdragelse{
		Fra: "ola", Til: "per", Aksjer: nr("1-100, 200-299"), Grunnlag: GrunnlagArv, VederlagPerAksje: Belop(1_500_000),
		Samtykke: &Samtykke{Status: SamtykkeGitt, Dato: d("2025-01-30")}, Forkjopsrett: &Forkjopsrett{Status: ForkjopUnntatt},
	}})
	var buf bytes.Buffer
	if err := b.Skriv(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"aksjer": "1-100, 200-299"`) || !strings.Contains(buf.String(), `"vederlag_per_aksje": 1.5`) {
		t.Errorf("uventet JSON:\n%s", buf.String())
	}
	b2, err := Les(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if tilstand(t, b2).Beholdning("per", "") != 200 {
		t.Error("beholdning etter import stemmer ikke")
	}
	// Ukjente felter avvises.
	if _, err := Les(strings.NewReader(strings.Replace(buf.String(), `"format"`, `"formatt"`, 1))); err == nil {
		t.Error("ukjent felt skulle gitt feil")
	}
	// Import av en bok som bryter reglene avvises.
	ugyldig := strings.Replace(buf.String(), `"status": "gitt"`, `"status": "nektet"`, 1)
	if _, err := Les(strings.NewReader(ugyldig)); err == nil {
		t.Error("import av ugyldig bok skulle feilet")
	}
}

func TestOversiktOgValidering(t *testing.T) {
	b := grunnbok(t, fri())
	_ = b.LeggTilAksjeeier(Aksjeeier{ID: "aase", Type: TypePerson, Navn: "Åse Ås"})
	_ = b.LeggTilAksjeeier(Aksjeeier{ID: "oyvind", Type: TypePerson, Navn: "Øyvind Ø", Fodselsdato: d("1970-01-01"), Adresse: "X", DigitalAdresse: "o@x"})
	mustLeggTil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-02-01"), Overdragelse: &Overdragelse{Fra: "ola", Til: "aase", Aksjer: nr("1")}})
	mustLeggTil(t, b, Transaksjon{Type: TOverdragelse, Dato: d("2025-02-01"), Overdragelse: &Overdragelse{Fra: "ola", Til: "oyvind", Aksjer: nr("2")}})
	o, err := b.Oversikt(Dato{}, true)
	if err != nil {
		t.Fatal(err)
	}
	var navn []string
	for _, l := range o.Aksjeeiere {
		navn = append(navn, l.Aksjeeier.Navn)
		if l.Aksjeeier.DigitalAdresse != "" {
			t.Error("digital adresse skal ikke være med i offentlig utskrift (§ 4-6)")
		}
	}
	if strings.Join(navn, "|") != "Kari Nordmann|Ola Nordmann|Øyvind Ø|Åse Ås" {
		t.Errorf("rekkefølge: %v", navn)
	}
	funn := b.Valider(d("2025-06-01"))
	if !HarFeil(funn) {
		t.Fatal("forventet feil for manglende opplysninger om Åse")
	}
	fant := false
	for _, f := range funn {
		if f.Alvor == Feil && strings.Contains(f.Melding, "Åse Ås") && f.Hjemmel == "§ 4-5 annet ledd" {
			fant = true
		}
	}
	if !fant {
		t.Errorf("fant ikke § 4-5-feil: %v", funn)
	}
	// Per dato før overdragelsene.
	o, _ = b.Oversikt(d("2025-01-31"), false)
	if len(o.Aksjeeiere) != 2 {
		t.Errorf("per 31.01 skal det være to eiere, fikk %d", len(o.Aksjeeiere))
	}
	var tekst bytes.Buffer
	o.SkrivTekst(&tekst)
	if !strings.Contains(tekst.String(), "30 000,00") {
		t.Errorf("tekstutskrift mangler aksjekapital:\n%s", tekst.String())
	}
	m, err := b.Melding("ola", Dato{}, d("2025-02-02"))
	if err != nil || !strings.Contains(m, "§ 4-10") || !strings.Contains(m, "19 998") {
		t.Errorf("melding: %v\n%s", err, m)
	}
}

func TestSlettAksjeeier(t *testing.T) {
	b := grunnbok(t, fri())
	if err := b.SlettAksjeeier("ola"); err == nil || !strings.Contains(err.Error(), "§ 4-7") {
		t.Errorf("forventet avslag etter § 4-7, fikk %v", err)
	}
	if err := b.SlettAksjeeier("invest"); err != nil {
		t.Error(err)
	}
}

func TestVedtektsendringInnforKlasser(t *testing.T) {
	b := grunnbok(t, fri())
	v := fri()
	v.Aksjeklasser = []Aksjeklasse{{Kode: "A"}, {Kode: "B"}}
	v.Klassebytte = true
	forventFeil(t, b, Transaksjon{Type: TVedtektsendring, Dato: d("2025-02-01"), Vedtektsendring: &Vedtektsendring{
		Beslutningsdato: d("2025-02-01"), Vedtekter: v,
	}}, "§ 4-1")
	mustLeggTil(t, b, Transaksjon{Type: TVedtektsendring, Dato: d("2025-02-01"), Vedtektsendring: &Vedtektsendring{
		Beslutningsdato: d("2025-02-01"), Vedtekter: v, KlasseForEksisterende: "A",
	}})
	mustLeggTil(t, b, Transaksjon{Type: TKlassebytte, Dato: d("2025-02-02"), Klassebytte: &Klassebytte{Aksjer: nr("20001-30000"), TilKlasse: "B"}})
	s := tilstand(t, b)
	if s.Beholdning("kari", "B") != 10000 || s.Beholdning("ola", "A") != 20000 {
		t.Error("klassene ble ikke satt riktig")
	}
}

func TestIDag(t *testing.T) {
	if IDag().Year() < 2000 || IDag().Location() != time.UTC {
		t.Error("IDag")
	}
}

func TestEksempelfil(t *testing.T) {
	b, err := LesFil("../eksempel/aksjebok.json")
	if err != nil {
		t.Fatal(err)
	}
	if funn := b.Valider(d("2026-03-01")); HarFeil(funn) {
		t.Errorf("eksempelfilen har feil: %v", funn)
	}
}
