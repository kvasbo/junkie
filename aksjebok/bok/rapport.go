package bok

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
)

// Oversikt er aksjeeierboken slik den står på en dato, i den formen § 4-5
// krever: aksjeeierne i alfabetisk orden med identitet, adresse, antall aksjer,
// aksjenumre og klasse.
type Oversikt struct {
	Selskap      Selskap             `json:"selskap"`
	Per          Dato                `json:"per"`
	Palydende    Belop               `json:"palydende"`
	Aksjekapital Belop               `json:"aksjekapital"`
	AntallAksjer int64               `json:"antall_aksjer"`
	EgneAksjer   int64               `json:"egne_aksjer,omitempty"`
	Aksjeklasser []Aksjeklasse       `json:"aksjeklasser,omitempty"`
	Vedtekter    Vedtekter           `json:"vedtekter"`
	Aksjeeiere   []EierLinje         `json:"aksjeeiere"`
	Pant         []PantLinje         `json:"pant,omitempty"`
	Anmerkninger []InnfortAnmerkning `json:"anmerkninger,omitempty"`
	Fullmakter   []FullmaktLinje     `json:"fullmakter,omitempty"`
}

// EierLinje er én aksjeeier i oversikten.
type EierLinje struct {
	Aksjeeier Aksjeeier   `json:"aksjeeier"`
	Antall    int64       `json:"antall"`
	Andel     float64     `json:"andel_prosent"`
	Stemmer   float64     `json:"stemmeandel_prosent"`
	Poster    []PostLinje `json:"poster"`
}

// PostLinje er en sammenhengende serie aksjer.
type PostLinje struct {
	Aksjer   Aksjenumre `json:"aksjer"`
	Antall   int64      `json:"antall"`
	Klasse   string     `json:"klasse,omitempty"`
	Ervervet Dato       `json:"ervervet,omitzero"`
	Innfort  Dato       `json:"innfort,omitzero"`
	Pant     []string   `json:"pant,omitempty"`
}

// PantLinje er et innført pant.
type PantLinje struct {
	ID        string     `json:"id"`
	Eier      string     `json:"eier"`
	Aksjer    Aksjenumre `json:"aksjer"`
	Panthaver Panthaver  `json:"panthaver"`
	Innfort   Dato       `json:"innfort"`
}

// FullmaktLinje er en registrert fullmakt.
type FullmaktLinje struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Registrert Dato   `json:"registrert"`
	Utloper    Dato   `json:"utloper"`
	Maks       Belop  `json:"maks_palydende"`
	Brukt      Belop  `json:"brukt_palydende"`
}

// sorteringsnokkel gir norsk alfabetisk rekkefølge (… z æ ø å).
func sorteringsnokkel(s string) string {
	r := strings.NewReplacer("æ", "{", "ø", "|", "å", "}", "ä", "{", "ö", "|", "aa", "}")
	return r.Replace(strings.ToLower(s))
}

// Oversikt lager aksjeeierboken per dato. Med offentlig utelates digital
// adresse, som ikke er offentlig etter § 4-6.
func (b *Aksjebok) Oversikt(per Dato, offentlig bool) (*Oversikt, error) {
	s, err := b.Tilstand(per)
	if err != nil {
		return nil, err
	}
	o := &Oversikt{
		Selskap:      b.Selskap,
		Per:          s.Per,
		Palydende:    s.Palydende,
		AntallAksjer: s.AntallAksjer(),
		EgneAksjer:   s.EgneAksjer(),
		Aksjeklasser: s.Vedtekter.Aksjeklasser,
		Vedtekter:    s.Vedtekter,
		Anmerkninger: s.Anmerkninger,
	}
	if s.Stiftet {
		o.Aksjekapital = s.Aksjekapital()
	}
	// Stemmeberettigede aksjer: ikke egne aksjer (§ 5-3 tredje ledd) og ikke
	// aksjer i klasser uten stemmerett.
	stemmer := func(p Post) int64 {
		if p.Eier == SelskapetID {
			return 0
		}
		if k, ok := s.Vedtekter.klasse(p.Klasse); ok && k.UtenStemmerett {
			return 0
		}
		return p.Antall()
	}
	var totaleStemmer int64
	linjer := map[string]*EierLinje{}
	for _, p := range s.poster {
		totaleStemmer += stemmer(p)
		l, ok := linjer[p.Eier]
		if !ok {
			a, _ := b.Eier(p.Eier)
			if offentlig {
				a.DigitalAdresse = ""
			}
			l = &EierLinje{Aksjeeier: a}
			linjer[p.Eier] = l
		}
		l.Antall += p.Antall()
		l.Stemmer += float64(stemmer(p))
		n := len(l.Poster)
		if n > 0 && l.Poster[n-1].Klasse == p.Klasse && l.Poster[n-1].Innfort == p.Innfort &&
			l.Poster[n-1].Ervervet == p.Ervervet && strings.Join(l.Poster[n-1].Pant, ",") == strings.Join(p.Pant, ",") {
			l.Poster[n-1].Aksjer = append(l.Poster[n-1].Aksjer, Intervall{p.Fra, p.Til})
			l.Poster[n-1].Antall += p.Antall()
			continue
		}
		l.Poster = append(l.Poster, PostLinje{
			Aksjer: Aksjenumre{{p.Fra, p.Til}}, Antall: p.Antall(), Klasse: p.Klasse,
			Ervervet: p.Ervervet, Innfort: p.Innfort, Pant: p.Pant,
		})
	}
	for _, l := range linjer {
		if o.AntallAksjer > 0 {
			l.Andel = 100 * float64(l.Antall) / float64(o.AntallAksjer)
		}
		if totaleStemmer > 0 {
			l.Stemmer = 100 * l.Stemmer / float64(totaleStemmer)
		}
		o.Aksjeeiere = append(o.Aksjeeiere, *l)
	}
	sort.Slice(o.Aksjeeiere, func(i, j int) bool {
		a, b := o.Aksjeeiere[i].Aksjeeier, o.Aksjeeiere[j].Aksjeeier
		if a.ID == SelskapetID || b.ID == SelskapetID {
			return b.ID == SelskapetID && a.ID != SelskapetID
		}
		ka, kb := sorteringsnokkel(a.Navn), sorteringsnokkel(b.Navn)
		if ka != kb {
			return ka < kb
		}
		return a.ID < b.ID
	})

	// Pant: aksjenumrene hentes fra postene, så de følger splitt og renummerering.
	pantAksjer := map[string]Aksjenumre{}
	for _, p := range s.poster {
		for _, id := range p.Pant {
			pantAksjer[id] = append(pantAksjer[id], Intervall{p.Fra, p.Til})
		}
	}
	for id, p := range s.Pant {
		a, _ := pantAksjer[id].normaliser()
		o.Pant = append(o.Pant, PantLinje{ID: id, Eier: p.Eier, Aksjer: a, Panthaver: p.Panthaver, Innfort: p.Innfort})
	}
	sort.Slice(o.Pant, func(i, j int) bool { return o.Pant[i].ID < o.Pant[j].ID })
	for _, f := range s.Fullmakter {
		o.Fullmakter = append(o.Fullmakter, FullmaktLinje{ID: f.ID, Type: f.Type, Registrert: f.Registrert, Utloper: f.Utloper, Maks: f.MaksPalydende, Brukt: f.Brukt})
	}
	sort.Slice(o.Fullmakter, func(i, j int) bool { return o.Fullmakter[i].ID < o.Fullmakter[j].ID })
	return o, nil
}

func identitet(a Aksjeeier) string {
	switch {
	case a.Type == TypePerson && !a.Fodselsdato.IsZero():
		return "f. " + a.Fodselsdato.Norsk()
	case a.Orgnr != "":
		return "org.nr. " + a.Orgnr
	}
	return ""
}

func adresse(a Aksjeeier) string {
	deler := []string{}
	if a.Adresse != "" {
		deler = append(deler, a.Adresse)
	}
	if a.Postadresse != "" && a.Postadresse != a.Adresse {
		deler = append(deler, "post: "+a.Postadresse)
	}
	if a.DigitalAdresse != "" {
		deler = append(deler, a.DigitalAdresse)
	}
	if a.Type == TypeSameie && a.Representant != "" {
		deler = append(deler, "representant: "+a.Representant)
	}
	return strings.Join(deler, "; ")
}

// SkrivTekst skriver oversikten som lesbar tekst.
func (o *Oversikt) SkrivTekst(w io.Writer) {
	fmt.Fprintf(w, "AKSJEEIERBOK for %s (org.nr. %s)\n", o.Selskap.Navn, o.Selskap.Orgnr)
	fmt.Fprintf(w, "Per %s\n\n", o.Per.Norsk())
	fmt.Fprintf(w, "Aksjekapital:  %s kr\n", o.Aksjekapital.Visning())
	fmt.Fprintf(w, "Pålydende:     %s kr\n", o.Palydende.Visning())
	fmt.Fprintf(w, "Antall aksjer: %s\n", tusenskille(o.AntallAksjer))
	if o.EgneAksjer > 0 {
		fmt.Fprintf(w, "Egne aksjer:   %s (gir ikke stemmerett, § 5-3)\n", tusenskille(o.EgneAksjer))
	}
	for _, k := range o.Aksjeklasser {
		tekst := k.Kode
		if k.Beskrivelse != "" {
			tekst += " – " + k.Beskrivelse
		}
		if k.UtenStemmerett {
			tekst += " (uten stemmerett)"
		}
		fmt.Fprintf(w, "Aksjeklasse:   %s\n", tekst)
	}
	v := o.Vedtekter
	fmt.Fprintf(w, "Vedtekter:     samtykke %s, forkjøpsrett %s, pant %s\n",
		jaNei(v.KreverSamtykke()), jaNei(v.HarForkjopsrett()), map[bool]string{true: "tillatt", false: "forbudt"}[v.TillaterPant()])
	fmt.Fprintln(w)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Aksjeeier\tIdentitet\tAntall\tAndel\tStemmer\tAksjenumre\tKlasse\tInnført\tPant")
	for _, l := range o.Aksjeeiere {
		for i, p := range l.Poster {
			navn, id, antall, andel, st := "", "", "", "", ""
			if i == 0 {
				navn = l.Aksjeeier.Navn
				id = identitet(l.Aksjeeier)
				antall = tusenskille(l.Antall)
				andel = prosent(l.Andel)
				st = prosent(l.Stemmer)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", navn, id, antall, andel, st, p.Aksjer, p.Klasse, p.Innfort.Norsk(), strings.Join(p.Pant, ", "))
		}
	}
	tw.Flush()

	fmt.Fprintln(w, "\nAdresser:")
	for _, l := range o.Aksjeeiere {
		if l.Aksjeeier.ID == SelskapetID {
			continue
		}
		fmt.Fprintf(w, "  %s: %s\n", l.Aksjeeier.Navn, adresse(l.Aksjeeier))
	}
	if len(o.Pant) > 0 {
		fmt.Fprintln(w, "\nPant (§ 4-8):")
		for _, p := range o.Pant {
			ph := p.Panthaver.Navn
			if p.Panthaver.Orgnr != "" {
				ph += ", org.nr. " + p.Panthaver.Orgnr
			}
			if p.Panthaver.Adresse != "" {
				ph += ", " + p.Panthaver.Adresse
			}
			fmt.Fprintf(w, "  %s: aksje %s, panthaver %s, innført %s\n", p.ID, p.Aksjer, ph, p.Innfort.Norsk())
		}
	}
	if len(o.Fullmakter) > 0 {
		fmt.Fprintln(w, "\nFullmakter:")
		for _, f := range o.Fullmakter {
			fmt.Fprintf(w, "  %s (%s): registrert %s, utløper %s, brukt %s av %s kr\n", f.ID, f.Type, f.Registrert.Norsk(), f.Utloper.Norsk(), f.Brukt.Visning(), f.Maks.Visning())
		}
	}
	if len(o.Anmerkninger) > 0 {
		fmt.Fprintln(w, "\nAnmerkninger (§ 4-7 annet ledd):")
		for _, a := range o.Anmerkninger {
			tekst := a.Tekst
			if len(a.Aksjer) > 0 {
				tekst += " (aksje " + a.Aksjer.String() + ")"
			}
			if a.Erverver != "" {
				tekst += " – erverver: " + a.Erverver
			}
			fmt.Fprintf(w, "  %s: %s\n", a.Dato.Norsk(), tekst)
		}
	}
}

func jaNei(b bool) string {
	if b {
		return "ja"
	}
	return "nei"
}

// Melding lager meldingen selskapet skal sende aksjeeieren når han eller hun
// innføres i aksjeeierboken eller innføringen endres (§ 4-10).
func (b *Aksjebok) Melding(id string, per, utstedt Dato) (string, error) {
	a, ok := b.Eier(id)
	if !ok {
		return "", fmt.Errorf("ukjent aksjeeier %q", id)
	}
	o, err := b.Oversikt(per, false)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "MELDING OM INNFØRING I AKSJEEIERBOKEN\n(aksjeloven § 4-10)\n\n")
	fmt.Fprintf(&sb, "Selskap:   %s, org.nr. %s\n", b.Selskap.Navn, b.Selskap.Orgnr)
	fmt.Fprintf(&sb, "Dato:      %s\n\n", utstedt.Norsk())
	fmt.Fprintf(&sb, "Aksjeeier: %s", a.Navn)
	if idt := identitet(a); idt != "" {
		fmt.Fprintf(&sb, ", %s", idt)
	}
	fmt.Fprintln(&sb)
	if adr := adresse(a); adr != "" {
		fmt.Fprintf(&sb, "Adresse:   %s\n", adr)
	}
	fmt.Fprintln(&sb)
	var linje *EierLinje
	for i := range o.Aksjeeiere {
		if o.Aksjeeiere[i].Aksjeeier.ID == id {
			linje = &o.Aksjeeiere[i]
		}
	}
	if linje == nil {
		fmt.Fprintf(&sb, "Per %s er %s ikke innført med aksjer i selskapet.\n", o.Per.Norsk(), a.Navn)
		return sb.String(), nil
	}
	fmt.Fprintf(&sb, "Per %s er følgende innført i aksjeeierboken:\n\n", o.Per.Norsk())
	fmt.Fprintf(&sb, "  Antall aksjer: %s av %s (%s)\n", tusenskille(linje.Antall), tusenskille(o.AntallAksjer), prosent(linje.Andel))
	fmt.Fprintf(&sb, "  Pålydende:     %s kr per aksje\n", o.Palydende.Visning())
	for _, p := range linje.Poster {
		fmt.Fprintf(&sb, "  Aksjenr. %s", p.Aksjer)
		if p.Klasse != "" {
			fmt.Fprintf(&sb, ", klasse %s", p.Klasse)
		}
		fmt.Fprintf(&sb, ", innført %s", p.Innfort.Norsk())
		if len(p.Pant) > 0 {
			fmt.Fprintf(&sb, ", pantsatt (%s)", strings.Join(p.Pant, ", "))
		}
		fmt.Fprintln(&sb)
	}
	for _, p := range o.Pant {
		if p.Eier == id {
			fmt.Fprintf(&sb, "\n  Pant %s: panthaver %s, innført %s\n", p.ID, p.Panthaver.Navn, p.Innfort.Norsk())
		}
	}
	fmt.Fprintf(&sb, "\nFor %s\n\n______________________\nStyret\n", b.Selskap.Navn)
	return sb.String(), nil
}

// Beskriv gir en kort tekst for en transaksjon.
func (b *Aksjebok) Beskriv(t Transaksjon) string {
	navn := func(id string) string {
		if a, ok := b.Eier(id); ok {
			return a.Navn
		}
		return id
	}
	tegninger := func(tg []Tegning) string {
		var d []string
		for _, x := range tg {
			d = append(d, fmt.Sprintf("%s %s (nr. %s)", navn(x.Aksjeeier), tusenskille(x.Antall), x.Aksjer))
		}
		return strings.Join(d, "; ")
	}
	var s string
	switch t.Type {
	case TStiftelse:
		st := t.Stiftelse
		s = fmt.Sprintf("Stiftelse, pålydende %s kr: %s", st.Palydende.Visning(), tegninger(st.Tegninger))
	case TOverdragelse:
		o := t.Overdragelse
		g := o.Grunnlag
		if g == "" {
			g = GrunnlagSalg
		}
		s = fmt.Sprintf("%s: %s aksjer (nr. %s) fra %s til %s", strings.ToUpper(g[:1])+g[1:], tusenskille(o.Aksjer.Antall()), o.Aksjer, navn(o.Fra), navn(o.Til))
		if o.VederlagPerAksje > 0 {
			s += fmt.Sprintf(", %s kr per aksje", o.VederlagPerAksje.Visning())
		}
	case TEmisjon:
		e := t.Emisjon
		s = fmt.Sprintf("Kapitalforhøyelse (%s), kurs %s kr: %s", e.Innskudd, e.Kurs.Visning(), tegninger(e.Tegninger))
		if e.Fullmakt != "" {
			s += " – styrefullmakt " + e.Fullmakt
		}
	case TFondsemisjon:
		f := t.Fondsemisjon
		if f.NyeAksjer == nil {
			s = fmt.Sprintf("Fondsemisjon: pålydende forhøyet til %s kr", f.NyPalydende.Visning())
		} else {
			var d []string
			for _, x := range f.Tildelinger {
				d = append(d, fmt.Sprintf("%s %s (nr. %s)", navn(x.Aksjeeier), tusenskille(x.Antall), x.Aksjer))
			}
			s = fmt.Sprintf("Fondsemisjon %d:%d: %s", f.NyeAksjer.Nye, f.NyeAksjer.Per, strings.Join(d, "; "))
		}
	case TSplitt:
		s = fmt.Sprintf("Aksjesplitt 1:%d", t.Splitt.Faktor)
	case TSpleis:
		s = fmt.Sprintf("Aksjespleis %d:1", t.Splitt.Faktor)
	case TNedsetting:
		n := t.Nedsetting
		if n.NyPalydende != 0 {
			s = fmt.Sprintf("Kapitalnedsetting (%s): pålydende nedsatt til %s kr", n.Formal, n.NyPalydende.Visning())
		} else {
			var d []string
			for _, x := range n.Innloste {
				d = append(d, fmt.Sprintf("%s %s (nr. %s)", navn(x.Aksjeeier), tusenskille(x.Antall), x.Aksjer))
			}
			s = fmt.Sprintf("Kapitalnedsetting (%s), innløst: %s", n.Formal, strings.Join(d, "; "))
		}
	case TPant:
		p := t.Pant
		s = fmt.Sprintf("Pant %s: aksje %s eid av %s, panthaver %s", p.ID, p.Aksjer, navn(p.Eier), p.Panthaver.Navn)
	case TPantSlettet:
		s = fmt.Sprintf("Pant %s slettet", t.PantSlettet.ID)
	case TFullmakt:
		f := t.Fullmakt
		s = fmt.Sprintf("Fullmakt %s (%s) registrert, inntil %s kr, utløper %s", f.ID, f.Type, f.MaksPalydende.Visning(), f.Utloper.Norsk())
	case TKlassebytte:
		s = fmt.Sprintf("Klassebytte: aksje %s til klasse %s", t.Klassebytte.Aksjer, t.Klassebytte.TilKlasse)
	case TVedtektsendring:
		s = "Vedtektsendring"
	case TRenummerering:
		s = "Renummerering av aksjene"
	case TAnmerkning:
		s = "Anmerkning: " + t.Anmerkning.Tekst
	}
	if t.Merknad != "" {
		s += " [" + t.Merknad + "]"
	}
	return s
}

// SkrivHistorikk skriver transaksjonsloggen. Med eier vises bare
// transaksjoner som berører den aksjeeieren.
func (b *Aksjebok) SkrivHistorikk(w io.Writer, eier string) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Nr\tDato\tType\tBeskrivelse")
	for _, t := range b.Transaksjoner {
		if eier != "" {
			berort := false
			for _, id := range t.parter() {
				if id == eier {
					berort = true
				}
			}
			if !berort {
				continue
			}
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", t.Nr, t.Dato.Norsk(), t.Type, b.Beskriv(t))
	}
	tw.Flush()
}

func prosent(p float64) string {
	return strings.Replace(fmt.Sprintf("%.2f %%", p), ".", ",", 1)
}
