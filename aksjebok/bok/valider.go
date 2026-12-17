package bok

import (
	"fmt"
	"slices"
	"strings"
)

// Valider spiller av hele boken og kontrollerer den mot aksjelovens krav per
// datoen idag. Funn med alvor Feil betyr at boken ikke er i samsvar med loven.
func (b *Aksjebok) Valider(idag Dato) []Funn {
	var funn []Funn
	leggTil := func(a Alvor, hjemmel, format string, args ...any) {
		funn = append(funn, Funn{Alvor: a, Hjemmel: hjemmel, Melding: fmt.Sprintf(format, args...)})
	}

	if b.Format != Format {
		leggTil(Feil, "", "ukjent format %q", b.Format)
	}
	if strings.TrimSpace(b.Selskap.Navn) == "" {
		leggTil(Feil, "", "selskapets navn mangler")
	}
	if !GyldigOrgnr(b.Selskap.Orgnr) {
		leggTil(Advarsel, "", "selskapets organisasjonsnummer %q er ugyldig eller mangler", b.Selskap.Orgnr)
	}

	sett := map[string]bool{}
	for _, a := range b.Aksjeeiere {
		kopi := a
		if err := kopi.kontroller(); err != nil {
			leggTil(Feil, "", "aksjeeier %q: %v", a.ID, err)
		}
		if sett[a.ID] {
			leggTil(Feil, "", "aksjeeier-ID %q er brukt to ganger", a.ID)
		}
		sett[a.ID] = true
	}

	s, err := b.Tilstand(Dato{})
	if err != nil {
		leggTil(Feil, "", "%v", err)
		return funn
	}
	funn = append(funn, s.Funn...)
	if len(b.Transaksjoner) == 0 {
		leggTil(Advarsel, "§ 4-5 første ledd", "boken har ingen transaksjoner; før stiftelsen først")
		return funn
	}

	// § 4-5 annet ledd: opplysninger om nåværende aksjeeiere.
	harAksjer := map[string]bool{}
	for _, p := range s.poster {
		harAksjer[p.Eier] = true
	}
	for _, a := range b.Aksjeeiere {
		if !harAksjer[a.ID] {
			continue
		}
		var mangler []string
		switch a.Type {
		case TypePerson:
			if a.Fodselsdato.IsZero() {
				mangler = append(mangler, "fødselsdato")
			}
			if a.Adresse == "" {
				mangler = append(mangler, "bostedsadresse")
			}
		case TypeSelskap:
			if a.Orgnr == "" {
				mangler = append(mangler, "organisasjonsnummer")
			}
			if a.Adresse == "" {
				mangler = append(mangler, "forretningsadresse")
			}
		case TypeSameie:
			if a.Adresse == "" {
				mangler = append(mangler, "adresse")
			}
		}
		if a.DigitalAdresse == "" {
			mangler = append(mangler, "digital adresse")
		}
		if len(mangler) > 0 {
			leggTil(Feil, "§ 4-5 annet ledd", "%s (%s) mangler %s", a.Navn, a.ID, strings.Join(mangler, ", "))
		}
		if a.Type == TypeSelskap && a.Orgnr != "" && len(a.Orgnr) == 9 && !GyldigOrgnr(a.Orgnr) {
			leggTil(Advarsel, "§ 4-5 annet ledd", "%s har organisasjonsnummer %s med ugyldig kontrollsiffer", a.Navn, a.Orgnr)
		}
		if a.Type == TypeSameie && strings.TrimSpace(a.Representant) == "" {
			leggTil(Feil, "§ 4-3", "%s eies i sameie; sameierne må oppnevne én som opptrer som aksjeeier overfor selskapet (representant)", a.Navn)
		}
	}

	// § 9-6 annet ledd: egne aksjer ervervet etter unntak.
	if !s.EgneUnntakFra.IsZero() {
		rest := s.Aksjekapital() - s.Palydende.mustGange(s.EgneAksjer())
		frist := s.EgneUnntakFra.PlussMaaneder(24)
		if rest < MinsteAksjekapital {
			if idag.Etter(frist) {
				leggTil(Feil, "§ 9-6 annet ledd", "egne aksjer ervervet etter § 9-6 skulle vært avhendet eller slettet innen %s", frist.Norsk())
			} else {
				leggTil(Advarsel, "§ 9-6 annet ledd", "egne aksjer må avhendes eller slettes innen %s", frist.Norsk())
			}
		}
	}

	// Fullmakter som er utløpt eller snart utløper.
	ider := make([]string, 0, len(s.Fullmakter))
	for id := range s.Fullmakter {
		ider = append(ider, id)
	}
	slices.Sort(ider)
	for _, id := range ider {
		f := s.Fullmakter[id]
		if idag.Etter(f.Utloper) {
			leggTil(Info, "", "fullmakt %q (%s) utløp %s", f.ID, f.Type, f.Utloper.Norsk())
		}
	}

	if s.Vedtekter.Verdipapirsentral != "" {
		leggTil(Advarsel, "§ 4-4", "aksjene er registrert i %s; aksjeeierregisteret der er det rettslig gjeldende", s.Vedtekter.Verdipapirsentral)
	}

	// Aksjeeiere som aldri har vært part i noen transaksjon.
	brukt := map[string]bool{}
	for _, t := range b.Transaksjoner {
		for _, id := range t.parter() {
			brukt[id] = true
		}
	}
	for _, a := range b.Aksjeeiere {
		if !brukt[a.ID] {
			leggTil(Info, "", "%s (%s) står i registeret, men har aldri eid aksjer", a.Navn, a.ID)
		}
	}
	return funn
}

// HarFeil sier om noen av funnene er feil.
func HarFeil(funn []Funn) bool {
	return slices.ContainsFunc(funn, func(f Funn) bool { return f.Alvor == Feil })
}
