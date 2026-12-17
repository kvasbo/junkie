package bok

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Ny lager en tom aksjebok for et selskap.
func Ny(navn, orgnr string) *Aksjebok {
	return &Aksjebok{Format: Format, Selskap: Selskap{Navn: navn, Orgnr: strings.ReplaceAll(orgnr, " ", "")}}
}

// Eier slår opp en aksjeeier. SelskapetID gir selskapet selv.
func (b *Aksjebok) Eier(id string) (Aksjeeier, bool) {
	if id == SelskapetID {
		return Aksjeeier{ID: SelskapetID, Type: TypeSelskap, Navn: b.Selskap.Navn + " (egne aksjer)", Orgnr: b.Selskap.Orgnr}, true
	}
	for _, a := range b.Aksjeeiere {
		if a.ID == id {
			return a, true
		}
	}
	return Aksjeeier{}, false
}

var idMonster = regexp.MustCompile(`^[\p{L}0-9][\p{L}0-9._-]*$`)

func (a *Aksjeeier) kontroller() error {
	a.ID = strings.TrimSpace(a.ID)
	if !idMonster.MatchString(a.ID) {
		return fmt.Errorf("ugyldig ID %q (bruk bokstaver, tall, punktum, bindestrek eller understrek)", a.ID)
	}
	if a.ID == SelskapetID {
		return fmt.Errorf("ID %q er reservert for selskapets egne aksjer", SelskapetID)
	}
	if strings.TrimSpace(a.Navn) == "" {
		return errors.New("navn mangler")
	}
	switch a.Type {
	case TypePerson, TypeSelskap, TypeSameie:
	default:
		return fmt.Errorf("ugyldig type %q (person, selskap, sameie)", a.Type)
	}
	a.Orgnr = strings.ReplaceAll(a.Orgnr, " ", "")
	return nil
}

// LeggTilAksjeeier registrerer en ny aksjeeier.
func (b *Aksjebok) LeggTilAksjeeier(a Aksjeeier) error {
	if err := a.kontroller(); err != nil {
		return err
	}
	if _, finnes := b.Eier(a.ID); finnes {
		return fmt.Errorf("aksjeeier %q finnes allerede", a.ID)
	}
	b.Aksjeeiere = append(b.Aksjeeiere, a)
	return nil
}

// EndreAksjeeier erstatter opplysningene om en aksjeeier.
func (b *Aksjebok) EndreAksjeeier(a Aksjeeier) error {
	if err := a.kontroller(); err != nil {
		return err
	}
	for i := range b.Aksjeeiere {
		if b.Aksjeeiere[i].ID == a.ID {
			b.Aksjeeiere[i] = a
			return nil
		}
	}
	return fmt.Errorf("ukjent aksjeeier %q", a.ID)
}

// SlettAksjeeier fjerner en aksjeeier som aldri har vært part i en
// transaksjon. Tidligere aksjeeiere skal oppbevares i minst ti år (§ 4-7
// tredje ledd), og fordi historikken utledes av transaksjonene kan de ikke
// slettes.
func (b *Aksjebok) SlettAksjeeier(id string) error {
	for _, t := range b.Transaksjoner {
		if slices.Contains(t.parter(), id) {
			return fmt.Errorf("%s er part i transaksjon %d og kan ikke slettes; opplysninger om tidligere aksjeeiere skal oppbevares i minst ti år (aksjeloven § 4-7 tredje ledd)", id, t.Nr)
		}
	}
	for i, a := range b.Aksjeeiere {
		if a.ID == id {
			b.Aksjeeiere = slices.Delete(b.Aksjeeiere, i, i+1)
			return nil
		}
	}
	return fmt.Errorf("ukjent aksjeeier %q", id)
}

// parter gir aksjeeier-ID-ene en transaksjon nevner.
func (t *Transaksjon) parter() []string {
	var ut []string
	switch {
	case t.Stiftelse != nil:
		for _, tg := range t.Stiftelse.Tegninger {
			ut = append(ut, tg.Aksjeeier)
		}
	case t.Overdragelse != nil:
		ut = append(ut, t.Overdragelse.Fra, t.Overdragelse.Til)
	case t.Emisjon != nil:
		for _, tg := range t.Emisjon.Tegninger {
			ut = append(ut, tg.Aksjeeier)
		}
	case t.Fondsemisjon != nil:
		for _, tg := range t.Fondsemisjon.Tildelinger {
			ut = append(ut, tg.Aksjeeier)
		}
	case t.Nedsetting != nil:
		for _, tg := range t.Nedsetting.Innloste {
			ut = append(ut, tg.Aksjeeier)
		}
	case t.Pant != nil:
		ut = append(ut, t.Pant.Eier)
	}
	return ut
}

// Tilstand spiller av transaksjonene til og med datoen per. Tom dato betyr
// alle transaksjoner.
func (b *Aksjebok) Tilstand(per Dato) (*Tilstand, error) {
	s := nyTilstand(b)
	var forrige Dato
	for i := range b.Transaksjoner {
		t := &b.Transaksjoner[i]
		if t.Nr != i+1 {
			return nil, fmt.Errorf("transaksjon nr. %d står på plass %d; numrene skal være fortløpende fra 1", t.Nr, i+1)
		}
		if !per.IsZero() && t.Dato.Etter(per) {
			break
		}
		if t.Dato.Foer(forrige) {
			return nil, fmt.Errorf("transaksjon %d (%s) er datert før transaksjon %d (%s); aksjeeierboken føres kronologisk", t.Nr, t.Dato.Norsk(), t.Nr-1, forrige.Norsk())
		}
		forrige = t.Dato
		if err := s.utfor(t); err != nil {
			return nil, fmt.Errorf("transaksjon %d (%s %s): %w", t.Nr, t.Type, t.Dato.Norsk(), err)
		}
	}
	if per.IsZero() {
		s.Per = IDag()
		if forrige.Etter(s.Per) {
			s.Per = forrige
		}
	} else {
		s.Per = per
	}
	return s, nil
}

// LeggTil kontrollerer og fører en ny transaksjon. Den får neste nummer og
// må ikke være datert før siste transaksjon. Hele boken spilles av på nytt,
// så transaksjonen føres bare om alt fortsatt er i samsvar med reglene.
// Returnerer funn (advarsler) knyttet til den nye transaksjonen.
func (b *Aksjebok) LeggTil(t Transaksjon) (*Transaksjon, []Funn, error) {
	t.Nr = len(b.Transaksjoner) + 1
	if n := len(b.Transaksjoner); n > 0 && t.Dato.Foer(b.Transaksjoner[n-1].Dato) {
		return nil, nil, fmt.Errorf("transaksjonen er datert %s, før siste innføring (%s); aksjeeierboken føres kronologisk", t.Dato.Norsk(), b.Transaksjoner[n-1].Dato.Norsk())
	}
	kopi := *b
	kopi.Transaksjoner = append(slices.Clone(b.Transaksjoner), t)
	s, err := kopi.Tilstand(Dato{})
	if err != nil {
		return nil, nil, err
	}
	b.Transaksjoner = kopi.Transaksjoner
	var funn []Funn
	for _, f := range s.Funn {
		if f.Transaksjon == t.Nr {
			funn = append(funn, f)
		}
	}
	return &b.Transaksjoner[len(b.Transaksjoner)-1], funn, nil
}

// AngreSiste fjerner siste transaksjon. Bruk med omhu: aksjeeierboken skal
// vise historikken, så rettelser bør normalt føres som nye transaksjoner.
func (b *Aksjebok) AngreSiste() (*Transaksjon, error) {
	n := len(b.Transaksjoner)
	if n == 0 {
		return nil, errors.New("ingen transaksjoner")
	}
	t := b.Transaksjoner[n-1]
	b.Transaksjoner = b.Transaksjoner[:n-1]
	return &t, nil
}

// Kontroller spiller av hele boken og sjekker at registeret er konsistent.
func (b *Aksjebok) Kontroller() error {
	if b.Format != Format {
		return fmt.Errorf("ukjent format %q (forventet %q)", b.Format, Format)
	}
	sett := map[string]bool{}
	for i := range b.Aksjeeiere {
		a := b.Aksjeeiere[i]
		if err := a.kontroller(); err != nil {
			return fmt.Errorf("aksjeeier %q: %w", b.Aksjeeiere[i].ID, err)
		}
		if sett[a.ID] {
			return fmt.Errorf("aksjeeier-ID %q er brukt to ganger", a.ID)
		}
		sett[a.ID] = true
	}
	_, err := b.Tilstand(Dato{})
	return err
}

// ---------------------------------------------------------------------------
// JSON
// ---------------------------------------------------------------------------

// Les leser og kontrollerer en aksjebok i JSON-format. Ukjente felter er feil,
// slik at skrivefeil i importfiler oppdages.
func Les(r io.Reader) (*Aksjebok, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var b Aksjebok
	if err := dec.Decode(&b); err != nil {
		return nil, fmt.Errorf("ugyldig JSON: %w", err)
	}
	if err := b.Kontroller(); err != nil {
		return nil, err
	}
	return &b, nil
}

// LesFil leser en aksjebok fra fil.
func LesFil(sti string) (*Aksjebok, error) {
	f, err := os.Open(sti)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := Les(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", sti, err)
	}
	return b, nil
}

// LesTransaksjoner leser én transaksjon eller en liste av transaksjoner.
func LesTransaksjoner(r io.Reader) ([]Transaksjon, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimSpace(data)
	var liste []Transaksjon
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > 0 && data[0] == '[' {
		err = dec.Decode(&liste)
	} else {
		var t Transaksjon
		err = dec.Decode(&t)
		liste = []Transaksjon{t}
	}
	if err != nil {
		return nil, fmt.Errorf("ugyldig JSON: %w", err)
	}
	return liste, nil
}

// Skriv skriver boken som formatert JSON.
func (b *Aksjebok) Skriv(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(b)
}

// LagreFil skriver boken atomisk til fil.
func (b *Aksjebok) LagreFil(sti string) error {
	if b.Format == "" {
		b.Format = Format
	}
	tmp, err := os.CreateTemp(filepath.Dir(sti), ".aksjebok-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := b.Skriv(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), sti)
}
