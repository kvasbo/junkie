// Kommandoen aksjebok fører aksjeeierbok for norske aksjeselskaper etter
// aksjeloven kapittel 4 II. Se README.md for bruk.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/kvasbo/junkie/aksjebok/bok"
)

const bruk = `aksjebok – aksjeeierbok for aksjeselskaper (aksjeloven kap. 4 II)

Bruk: aksjebok [-f fil.json] <kommando> [flagg]

Filen er standard aksjebok.json, eller miljøvariabelen AKSJEBOK_FIL.

Oppsett
  init           Opprett ny aksjebok (--navn, --orgnr)
  aksjeeier      legg-til | endre | slett | liste

Transaksjoner (alle tar --dato, standard i dag, og --merknad)
  stiftelse      Stiftelse med første tegninger og vedtekter
  overdragelse   Eierskifte (salg, gave, arv …), §§ 4-7, 4-12 til 4-23
  emisjon        Kapitalforhøyelse ved nytegning, kap. 10 I/II
  fondsemisjon   Kapitalforhøyelse ved fondsemisjon, §§ 10-20 til 10-23
  splitt         Aksjesplitt (pålydende deles)
  spleis         Aksjespleis (pålydende ganges)
  nedsetting     Kapitalnedsetting, kap. 12
  pant           Innføring av pant, § 4-8
  pant-slett     Sletting av pant
  fullmakt       Registrert styrefullmakt (§ 10-14 eller § 9-4)
  klassebytte    Bytte mellom aksjeklasser, § 4-1 annet ledd
  vedtekter      Vedtektsendring som påvirker aksjeboken
  renummerer     Gi aksjene fortløpende numre
  anmerkning     Anmerkning, § 4-7 annet ledd
  tx FIL         Før transaksjon(er) fra JSON-fil ("-" for stdin)
  angre          Fjern siste transaksjon (krever --ja)

Utskrift og kontroll
  vis            Aksjeeierboken (--per DATO, --offentlig, --json)
  historikk      Transaksjonslogg (--aksjeeier ID)
  melding ID     Melding til aksjeeier etter § 4-10
  valider        Kontroller boken mot loven

Import og eksport
  eksport        Skriv boken som JSON (-o fil, --oversikt for utregnet beholdning)
  import FIL     Les og kontroller en JSON-bok og gjør den til gjeldende (--erstatt)
`

func main() {
	if err := kjor(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "feil:", err)
		os.Exit(1)
	}
}

func kjor(args []string, ut io.Writer) error {
	global := flag.NewFlagSet("aksjebok", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	standard := os.Getenv("AKSJEBOK_FIL")
	if standard == "" {
		standard = "aksjebok.json"
	}
	fil := global.String("f", standard, "aksjebokfil")
	if err := global.Parse(args); err != nil {
		fmt.Fprint(ut, bruk)
		return err
	}
	rest := global.Args()
	if len(rest) == 0 || rest[0] == "hjelp" || rest[0] == "-h" || rest[0] == "--help" {
		fmt.Fprint(ut, bruk)
		return nil
	}
	k := &kontekst{fil: *fil, ut: ut}
	kmd, args := rest[0], rest[1:]
	switch kmd {
	case "init":
		return k.init(args)
	case "aksjeeier":
		return k.aksjeeier(args)
	case "stiftelse":
		return k.stiftelse(args)
	case "overdragelse":
		return k.overdragelse(args)
	case "emisjon":
		return k.emisjon(args)
	case "fondsemisjon":
		return k.fondsemisjon(args)
	case "splitt":
		return k.splitt(args, bok.TSplitt)
	case "spleis":
		return k.splitt(args, bok.TSpleis)
	case "nedsetting":
		return k.nedsetting(args)
	case "pant":
		return k.pant(args)
	case "pant-slett":
		return k.pantSlett(args)
	case "fullmakt":
		return k.fullmakt(args)
	case "klassebytte":
		return k.klassebytte(args)
	case "vedtekter":
		return k.vedtekter(args)
	case "renummerer":
		return k.renummerer(args)
	case "anmerkning":
		return k.anmerkning(args)
	case "tx":
		return k.tx(args)
	case "angre":
		return k.angre(args)
	case "vis":
		return k.vis(args)
	case "historikk":
		return k.historikk(args)
	case "melding":
		return k.melding(args)
	case "valider":
		return k.valider(args)
	case "eksport":
		return k.eksport(args)
	case "import":
		return k.importer(args)
	}
	return fmt.Errorf("ukjent kommando %q (se aksjebok hjelp)", kmd)
}

// ---------------------------------------------------------------------------
// Hjelpere
// ---------------------------------------------------------------------------

type kontekst struct {
	fil string
	ut  io.Writer
}

func (k *kontekst) les() (*bok.Aksjebok, error) {
	b, err := bok.LesFil(k.fil)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("finner ikke %s; opprett med «aksjebok init»", k.fil)
	}
	return b, err
}

func (k *kontekst) lagre(b *bok.Aksjebok) error { return b.LagreFil(k.fil) }

type datoFlagg struct{ d *bok.Dato }

func (f datoFlagg) String() string {
	if f.d == nil {
		return ""
	}
	return f.d.String()
}
func (f datoFlagg) Set(s string) error {
	v, err := bok.ParseDato(s)
	if err != nil {
		return err
	}
	*f.d = v
	return nil
}

type belopFlagg struct{ b *bok.Belop }

func (f belopFlagg) String() string {
	if f.b == nil {
		return ""
	}
	return f.b.String()
}
func (f belopFlagg) Set(s string) error {
	v, err := bok.ParseBelop(s)
	if err != nil {
		return err
	}
	*f.b = v
	return nil
}

type aksjeFlagg struct{ a *bok.Aksjenumre }

func (f aksjeFlagg) String() string {
	if f.a == nil {
		return ""
	}
	return f.a.String()
}
func (f aksjeFlagg) Set(s string) error {
	v, err := bok.ParseAksjenumre(s)
	if err != nil {
		return err
	}
	*f.a = v
	return nil
}

type flere []string

func (f *flere) String() string     { return strings.Join(*f, ", ") }
func (f *flere) Set(s string) error { *f = append(*f, s); return nil }

type flaggsett struct {
	*flag.FlagSet
	dato    bok.Dato
	merknad string
}

func nyeFlagg(navn string, transaksjon bool) *flaggsett {
	fs := &flaggsett{FlagSet: flag.NewFlagSet(navn, flag.ContinueOnError)}
	if transaksjon {
		fs.dato = bok.IDag()
		fs.Var(datoFlagg{&fs.dato}, "dato", "dato for innføringen/virkningen (ÅÅÅÅ-MM-DD), standard i dag")
		fs.StringVar(&fs.merknad, "merknad", "", "fritekst")
	}
	return fs
}

func (fs *flaggsett) datoVerdi(navn, hjelp string) *bok.Dato {
	d := new(bok.Dato)
	fs.Var(datoFlagg{d}, navn, hjelp)
	return d
}

func (fs *flaggsett) belop(navn, hjelp string) *bok.Belop {
	b := new(bok.Belop)
	fs.Var(belopFlagg{b}, navn, hjelp)
	return b
}

func (fs *flaggsett) aksjer(navn, hjelp string) *bok.Aksjenumre {
	a := new(bok.Aksjenumre)
	fs.Var(aksjeFlagg{a}, navn, hjelp)
	return a
}

func (fs *flaggsett) satt(navn string) bool {
	funnet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == navn {
			funnet = true
		}
	})
	return funnet
}

// parseTegning tolker "id:antall[:klasse]".
func parseTegning(s string) (bok.Tegning, error) {
	deler := strings.Split(s, ":")
	if len(deler) < 2 || len(deler) > 3 {
		return bok.Tegning{}, fmt.Errorf("tegning %q: bruk id:antall eller id:antall:klasse", s)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(deler[1]), 10, 64)
	if err != nil || n <= 0 {
		return bok.Tegning{}, fmt.Errorf("tegning %q: ugyldig antall", s)
	}
	t := bok.Tegning{Aksjeeier: strings.TrimSpace(deler[0]), Antall: n}
	if len(deler) == 3 {
		t.Klasse = strings.TrimSpace(deler[2])
	}
	return t, nil
}

func parseTegninger(liste []string) ([]bok.Tegning, error) {
	if len(liste) == 0 {
		return nil, errors.New("minst én --tegning id:antall er påkrevd")
	}
	var ut []bok.Tegning
	for _, s := range liste {
		t, err := parseTegning(s)
		if err != nil {
			return nil, err
		}
		ut = append(ut, t)
	}
	return ut, nil
}

func (k *kontekst) skrivFunn(funn []bok.Funn) {
	for _, f := range funn {
		fmt.Fprintln(k.ut, "  "+f.String())
	}
}

// fører legger til transaksjonen, lagrer og skriver resultatet.
func (k *kontekst) forer(fs *flaggsett, t bok.Transaksjon) error {
	b, err := k.les()
	if err != nil {
		return err
	}
	return k.forerI(b, fs, t)
}

func (k *kontekst) forerI(b *bok.Aksjebok, fs *flaggsett, t bok.Transaksjon) error {
	if fs != nil {
		t.Dato = fs.dato
		t.Merknad = fs.merknad
	}
	ny, funn, err := b.LeggTil(t)
	if err != nil {
		return err
	}
	if err := k.lagre(b); err != nil {
		return err
	}
	fmt.Fprintf(k.ut, "Ført transaksjon %d (%s): %s\n", ny.Nr, ny.Dato.Norsk(), b.Beskriv(*ny))
	k.skrivFunn(funn)
	return nil
}

func ingenArgumenter(fs *flaggsett) error {
	if fs.NArg() > 0 {
		return fmt.Errorf("uventet argument %q", fs.Arg(0))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Oppsett
// ---------------------------------------------------------------------------

func (k *kontekst) init(args []string) error {
	fs := nyeFlagg("init", false)
	navn := fs.String("navn", "", "selskapets foretaksnavn")
	orgnr := fs.String("orgnr", "", "organisasjonsnummer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *navn == "" {
		return errors.New("--navn er påkrevd")
	}
	if _, err := os.Stat(k.fil); err == nil {
		return fmt.Errorf("%s finnes allerede", k.fil)
	}
	b := bok.Ny(*navn, *orgnr)
	if *orgnr != "" && !bok.GyldigOrgnr(b.Selskap.Orgnr) {
		fmt.Fprintf(k.ut, "Advarsel: organisasjonsnummer %s har ugyldig kontrollsiffer\n", *orgnr)
	}
	if err := k.lagre(b); err != nil {
		return err
	}
	fmt.Fprintf(k.ut, "Opprettet %s for %s. Legg inn aksjeeiere og før stiftelsen.\n", k.fil, *navn)
	return nil
}

func (k *kontekst) aksjeeier(args []string) error {
	if len(args) == 0 {
		return errors.New("bruk: aksjeeier legg-til | endre | slett ID | liste")
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	switch args[0] {
	case "liste":
		for _, a := range b.Aksjeeiere {
			fmt.Fprintf(k.ut, "%-14s %-8s %s\n", a.ID, a.Type, a.Navn)
		}
		return nil
	case "slett":
		if len(args) != 2 {
			return errors.New("bruk: aksjeeier slett ID")
		}
		if err := b.SlettAksjeeier(args[1]); err != nil {
			return err
		}
		if err := k.lagre(b); err != nil {
			return err
		}
		fmt.Fprintf(k.ut, "Slettet %s\n", args[1])
		return nil
	case "legg-til", "endre":
	default:
		return fmt.Errorf("ukjent underkommando %q", args[0])
	}
	endre := args[0] == "endre"
	fs := nyeFlagg("aksjeeier "+args[0], false)
	id := fs.String("id", "", "kort ID, f.eks. ola")
	typ := fs.String("type", bok.TypePerson, "person, selskap eller sameie")
	navn := fs.String("navn", "", "navn eller foretaksnavn")
	fodt := fs.datoVerdi("fodselsdato", "fødselsdato (personer)")
	orgnr := fs.String("orgnr", "", "organisasjonsnummer (selskaper)")
	epost := fs.String("digital-adresse", "", "digital adresse, f.eks. e-post")
	adr := fs.String("adresse", "", "bostedsadresse / forretningsadresse")
	post := fs.String("postadresse", "", "postadresse")
	rep := fs.String("representant", "", "representant for sameie (§ 4-3)")
	var sameiere flere
	fs.Var(&sameiere, "sameier", "sameier (kan gjentas)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if err := ingenArgumenter(fs); err != nil {
		return err
	}
	a := bok.Aksjeeier{ID: *id, Type: *typ, Navn: *navn, Fodselsdato: *fodt, Orgnr: *orgnr,
		DigitalAdresse: *epost, Adresse: *adr, Postadresse: *post, Representant: *rep, Sameiere: sameiere}
	if endre {
		gammel, ok := b.Eier(*id)
		if !ok || *id == bok.SelskapetID {
			return fmt.Errorf("ukjent aksjeeier %q", *id)
		}
		// Bare oppgitte felter endres.
		if !fs.satt("type") {
			a.Type = gammel.Type
		}
		if !fs.satt("navn") {
			a.Navn = gammel.Navn
		}
		if !fs.satt("fodselsdato") {
			a.Fodselsdato = gammel.Fodselsdato
		}
		if !fs.satt("orgnr") {
			a.Orgnr = gammel.Orgnr
		}
		if !fs.satt("digital-adresse") {
			a.DigitalAdresse = gammel.DigitalAdresse
		}
		if !fs.satt("adresse") {
			a.Adresse = gammel.Adresse
		}
		if !fs.satt("postadresse") {
			a.Postadresse = gammel.Postadresse
		}
		if !fs.satt("representant") {
			a.Representant = gammel.Representant
		}
		if !fs.satt("sameier") {
			a.Sameiere = gammel.Sameiere
		}
		err = b.EndreAksjeeier(a)
	} else {
		err = b.LeggTilAksjeeier(a)
	}
	if err != nil {
		return err
	}
	if err := k.lagre(b); err != nil {
		return err
	}
	if endre {
		fmt.Fprintf(k.ut, "Endret %s. Husk melding til aksjeeieren om endringen (aksjeloven § 4-10 annet ledd).\n", a.ID)
	} else {
		fmt.Fprintf(k.ut, "La til %s (%s)\n", a.ID, a.Navn)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Transaksjoner
// ---------------------------------------------------------------------------

func lesVedtekter(sti string) (bok.Vedtekter, error) {
	var v bok.Vedtekter
	f, err := os.Open(sti)
	if err != nil {
		return v, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, fmt.Errorf("%s: %w", sti, err)
	}
	return v, nil
}

func (k *kontekst) stiftelse(args []string) error {
	fs := nyeFlagg("stiftelse", true)
	pal := fs.belop("palydende", "aksjenes pålydende i kroner")
	var tegninger flere
	fs.Var(&tegninger, "tegning", "id:antall[:klasse] (kan gjentas; aksjene nummereres i denne rekkefølgen)")
	kurs := fs.belop("kurs", "tegningskurs per aksje (standard pålydende)")
	samtykke := fs.Bool("samtykke", true, "erverv krever samtykke (§ 4-15 annet ledd)")
	forkjop := fs.Bool("forkjopsrett", true, "aksjeeierne har forkjøpsrett (§ 4-19)")
	pant := fs.Bool("pant", true, "aksjer kan pantsettes (§ 4-8)")
	vfil := fs.String("vedtekter", "", "JSON-fil med vedtekter (overstyrer --samtykke/--forkjopsrett/--pant)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	tg, err := parseTegninger(tegninger)
	if err != nil {
		return err
	}
	for i := range tg {
		tg[i].Kurs = *kurs
	}
	v := bok.Vedtekter{SamtykkeKreves: bok.Bool(*samtykke), Forkjopsrett: bok.Bool(*forkjop), PantTillatt: bok.Bool(*pant)}
	if *vfil != "" {
		if v, err = lesVedtekter(*vfil); err != nil {
			return err
		}
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TStiftelse, Stiftelse: &bok.Stiftelse{Palydende: *pal, Vedtekter: v, Tegninger: tg}})
}

// velgAksjer finner de laveste aksjenumrene en eier har.
func velgAksjer(b *bok.Aksjebok, eier string, antall int64, klasse string) (bok.Aksjenumre, error) {
	s, err := b.Tilstand(bok.Dato{})
	if err != nil {
		return nil, err
	}
	var ut bok.Aksjenumre
	igjen := antall
	for _, p := range s.Poster() {
		if igjen == 0 {
			break
		}
		if p.Eier != eier || (klasse != "" && p.Klasse != klasse) {
			continue
		}
		n := min(p.Antall(), igjen)
		ut = append(ut, bok.Intervall{Fra: p.Fra, Til: p.Fra + n - 1})
		igjen -= n
	}
	if igjen > 0 {
		return nil, fmt.Errorf("%s har bare %d aksjer", eier, antall-igjen)
	}
	return ut, nil
}

func (k *kontekst) overdragelse(args []string) error {
	fs := nyeFlagg("overdragelse", true)
	fra := fs.String("fra", "", "avhender (ID, eller «selskapet» for egne aksjer)")
	til := fs.String("til", "", "erverver (ID, eller «selskapet»)")
	aksjer := fs.aksjer("aksjer", "aksjenumre, f.eks. \"1-100, 151\"")
	antall := fs.Int64("antall", 0, "antall aksjer (velger avhenderens laveste numre)")
	klasse := fs.String("klasse", "", "aksjeklasse ved --antall")
	grunnlag := fs.String("grunnlag", bok.GrunnlagSalg, "salg, gave, arv, skifte, tvangssalg, tvangsinndrivelse, fusjon, fisjon, innlosning, annet")
	avtale := fs.datoVerdi("avtaledato", "dato for ervervet (standard --dato)")
	meldt := fs.datoVerdi("meldt", "dato selskapet fikk melding om ervervet, § 4-12 (standard avtaledato)")
	vederlag := fs.belop("vederlag", "vederlag per aksje")
	samtykke := fs.String("samtykke", "", "gitt:ÅÅÅÅ-MM-DD | ansett_gitt (§ 4-16)")
	forkjop := fs.String("forkjopsrett", "", "frafalt | utlopt | unntatt | utovd (§§ 4-19 til 4-23)")
	fullmakt := fs.String("fullmakt", "", "fullmakt-ID ved erverv av egne aksjer (§ 9-4)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := ingenArgumenter(fs); err != nil {
		return err
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	if (len(*aksjer) > 0) == (*antall > 0) {
		return errors.New("oppgi enten --aksjer eller --antall")
	}
	if *antall > 0 {
		if *aksjer, err = velgAksjer(b, *fra, *antall, *klasse); err != nil {
			return err
		}
	}
	o := &bok.Overdragelse{Fra: *fra, Til: *til, Aksjer: *aksjer, Grunnlag: *grunnlag, Avtaledato: *avtale,
		Meldt: *meldt, VederlagPerAksje: *vederlag, Fullmakt: *fullmakt}
	if *samtykke != "" {
		status, dato, _ := strings.Cut(*samtykke, ":")
		o.Samtykke = &bok.Samtykke{Status: status}
		if dato != "" {
			if o.Samtykke.Dato, err = bok.ParseDato(dato); err != nil {
				return err
			}
		}
	}
	if *forkjop != "" {
		o.Forkjopsrett = &bok.Forkjopsrett{Status: *forkjop}
	}
	return k.forerI(b, fs, bok.Transaksjon{Type: bok.TOverdragelse, Overdragelse: o})
}

func (k *kontekst) emisjon(args []string) error {
	fs := nyeFlagg("emisjon", true)
	beslutning := fs.datoVerdi("beslutning", "dato for generalforsamlingens (eller styrets) beslutning")
	frist := fs.datoVerdi("tegningsfrist", "tegningsfrist")
	meldt := fs.datoVerdi("meldt", "dato meldt til Foretaksregisteret")
	kurs := fs.belop("kurs", "tegningskurs per aksje")
	pal := fs.belop("palydende", "kontroll av pålydende (valgfritt)")
	innskudd := fs.String("innskudd", bok.InnskuddPenger, "penger, tingsinnskudd eller motregning")
	fraveket := fs.Bool("fraveket", false, "generalforsamlingen har fraveket fortrinnsretten (§ 10-5)")
	fullmakt := fs.String("fullmakt", "", "styrefullmakt-ID (§ 10-14)")
	klasse := fs.String("klasse", "", "aksjeklasse for de nye aksjene")
	var tegninger flere
	fs.Var(&tegninger, "tegning", "id:antall[:klasse] (kan gjentas)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	tg, err := parseTegninger(tegninger)
	if err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TEmisjon, Emisjon: &bok.Emisjon{
		Beslutningsdato: *beslutning, Tegningsfrist: *frist, MeldtForetaksregisteret: *meldt, Kurs: *kurs,
		Palydende: *pal, Innskudd: *innskudd, FortrinnsrettFraveket: *fraveket, Fullmakt: *fullmakt,
		Klasse: *klasse, Tegninger: tg,
	}})
}

func (k *kontekst) fondsemisjon(args []string) error {
	fs := nyeFlagg("fondsemisjon", true)
	beslutning := fs.datoVerdi("beslutning", "dato for generalforsamlingens beslutning")
	forhold := fs.String("forhold", "", "nye:eksisterende, f.eks. 1:4 (nye aksjer)")
	pal := fs.belop("ny-palydende", "ny pålydende (forhøyelse av pålydende)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	f := &bok.Fondsemisjon{Beslutningsdato: *beslutning, NyPalydende: *pal}
	if *forhold != "" {
		a, c, ok := strings.Cut(*forhold, ":")
		nye, e1 := strconv.ParseInt(a, 10, 64)
		per, e2 := strconv.ParseInt(c, 10, 64)
		if !ok || e1 != nil || e2 != nil {
			return fmt.Errorf("ugyldig forhold %q, bruk f.eks. 1:4", *forhold)
		}
		f.NyeAksjer = &bok.Forhold{Nye: nye, Per: per}
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TFondsemisjon, Fondsemisjon: f})
}

func (k *kontekst) splitt(args []string, typ bok.Type) error {
	fs := nyeFlagg(string(typ), true)
	beslutning := fs.datoVerdi("beslutning", "dato for generalforsamlingens vedtektsendring")
	faktor := fs.Int64("faktor", 0, "splitt: hver aksje blir N; spleis: N aksjer blir én")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: typ, Splitt: &bok.Splitt{Beslutningsdato: *beslutning, Faktor: *faktor}})
}

func (k *kontekst) nedsetting(args []string) error {
	fs := nyeFlagg("nedsetting", true)
	beslutning := fs.datoVerdi("beslutning", "dato for generalforsamlingens beslutning")
	formal := fs.String("formal", "", "dekning_tap, utdeling, sletting_egne_aksjer eller fond (§ 12-1)")
	pal := fs.belop("ny-palydende", "ny pålydende")
	aksjer := fs.aksjer("aksjer", "aksjer som innløses eller slettes")
	utdeling := fs.belop("utdeling", "utdeling per aksje")
	uten := fs.Bool("uten-kreditorvarsel", false, "vedtektsbestemt innløsning etter § 12-7 annet ledd")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TNedsetting, Nedsetting: &bok.Nedsetting{
		Beslutningsdato: *beslutning, Formal: *formal, NyPalydende: *pal, Aksjer: *aksjer,
		UtdelingPerAksje: *utdeling, UtenKreditorvarsel: *uten,
	}})
}

func (k *kontekst) pant(args []string) error {
	fs := nyeFlagg("pant", true)
	id := fs.String("id", "", "pant-ID")
	eier := fs.String("eier", "", "pantsetter (aksjeeier-ID)")
	aksjer := fs.aksjer("aksjer", "pantsatte aksjer")
	navn := fs.String("panthaver", "", "panthaverens navn")
	orgnr := fs.String("panthaver-orgnr", "", "panthaverens organisasjonsnummer")
	adr := fs.String("panthaver-adresse", "", "panthaverens adresse")
	meldt := fs.datoVerdi("meldt", "dato selskapet fikk melding om pantsettelsen")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TPant, Pant: &bok.Pantsettelse{
		ID: *id, Eier: *eier, Aksjer: *aksjer, Meldt: *meldt,
		Panthaver: bok.Panthaver{Navn: *navn, Orgnr: *orgnr, Adresse: *adr},
	}})
}

func (k *kontekst) pantSlett(args []string) error {
	fs := nyeFlagg("pant-slett", true)
	id := fs.String("id", "", "pant-ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TPantSlettet, PantSlettet: &bok.PantSletting{ID: *id}})
}

func (k *kontekst) fullmakt(args []string) error {
	fs := nyeFlagg("fullmakt", true)
	id := fs.String("id", "", "fullmakt-ID")
	typ := fs.String("type", "", "kapitalforhoyelse (§ 10-14) eller egne_aksjer (§ 9-4)")
	beslutning := fs.datoVerdi("beslutning", "dato for generalforsamlingens beslutning")
	utloper := fs.datoVerdi("utloper", "siste gyldighetsdag")
	maks := fs.belop("maks", "høyeste samlede pålydende")
	minPris := fs.belop("min-pris", "minste pris per aksje (egne aksjer)")
	maksPris := fs.belop("maks-pris", "høyeste pris per aksje (egne aksjer)")
	fravike := fs.Bool("kan-fravike", false, "fortrinnsretten kan fravikes (§ 10-14 annet ledd nr. 3)")
	ting := fs.Bool("tingsinnskudd", false, "omfatter innskudd i annet enn penger (§ 10-14 annet ledd nr. 4)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	fmt.Fprintln(k.ut, "Merk: --dato er datoen fullmakten ble registrert i Foretaksregisteret.")
	return k.forer(fs, bok.Transaksjon{Type: bok.TFullmakt, Fullmakt: &bok.Fullmakt{
		ID: *id, Type: *typ, Beslutningsdato: *beslutning, Utloper: *utloper, MaksPalydende: *maks,
		MinPris: *minPris, MaksPris: *maksPris, FortrinnsrettKanFravikes: *fravike, Tingsinnskudd: *ting,
	}})
}

func (k *kontekst) klassebytte(args []string) error {
	fs := nyeFlagg("klassebytte", true)
	aksjer := fs.aksjer("aksjer", "aksjer som bytter klasse")
	til := fs.String("til-klasse", "", "ny klasse")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TKlassebytte, Klassebytte: &bok.Klassebytte{Aksjer: *aksjer, TilKlasse: *til}})
}

func (k *kontekst) vedtekter(args []string) error {
	fs := nyeFlagg("vedtekter", true)
	beslutning := fs.datoVerdi("beslutning", "dato for generalforsamlingens beslutning")
	vfil := fs.String("fil", "", "JSON-fil med de nye vedtektene (ellers endres bare oppgitte flagg)")
	samtykke := fs.Bool("samtykke", true, "erverv krever samtykke")
	forkjop := fs.Bool("forkjopsrett", true, "aksjeeierne har forkjøpsrett")
	pant := fs.Bool("pant", true, "aksjer kan pantsettes")
	eksisterende := fs.String("klasse-for-eksisterende", "", "klasse for eksisterende aksjer når klasser innføres")
	if err := fs.Parse(args); err != nil {
		return err
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	var v bok.Vedtekter
	if *vfil != "" {
		if v, err = lesVedtekter(*vfil); err != nil {
			return err
		}
	} else {
		s, err := b.Tilstand(bok.Dato{})
		if err != nil {
			return err
		}
		v = s.Vedtekter
		if fs.satt("samtykke") {
			v.SamtykkeKreves = bok.Bool(*samtykke)
		}
		if fs.satt("forkjopsrett") {
			v.Forkjopsrett = bok.Bool(*forkjop)
		}
		if fs.satt("pant") {
			v.PantTillatt = bok.Bool(*pant)
		}
	}
	return k.forerI(b, fs, bok.Transaksjon{Type: bok.TVedtektsendring, Vedtektsendring: &bok.Vedtektsendring{
		Beslutningsdato: *beslutning, Vedtekter: v, KlasseForEksisterende: *eksisterende,
	}})
}

func (k *kontekst) renummerer(args []string) error {
	fs := nyeFlagg("renummerer", true)
	if err := fs.Parse(args); err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TRenummerering, Renummerering: &bok.Renummerering{}})
}

func (k *kontekst) anmerkning(args []string) error {
	fs := nyeFlagg("anmerkning", true)
	tekst := fs.String("tekst", "", "anmerkningen")
	aksjer := fs.aksjer("aksjer", "aksjer anmerkningen gjelder")
	erverver := fs.String("erverver", "", "erververens navn og adresse, så vidt mulig (§ 4-7 annet ledd)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return k.forer(fs, bok.Transaksjon{Type: bok.TAnmerkning, Anmerkning: &bok.Anmerkning{Tekst: *tekst, Aksjer: *aksjer, Erverver: *erverver}})
}

func apne(sti string) (io.ReadCloser, error) {
	if sti == "-" {
		return io.NopCloser(os.Stdin), nil
	}
	return os.Open(sti)
}

func (k *kontekst) tx(args []string) error {
	if len(args) != 1 {
		return errors.New("bruk: aksjebok tx FIL.json (én transaksjon eller en liste)")
	}
	r, err := apne(args[0])
	if err != nil {
		return err
	}
	defer r.Close()
	liste, err := bok.LesTransaksjoner(r)
	if err != nil {
		return err
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	// Alle eller ingen.
	for i, t := range liste {
		ny, funn, err := b.LeggTil(t)
		if err != nil {
			return fmt.Errorf("transaksjon %d i filen: %w (ingenting er ført)", i+1, err)
		}
		fmt.Fprintf(k.ut, "Transaksjon %d (%s): %s\n", ny.Nr, ny.Dato.Norsk(), b.Beskriv(*ny))
		k.skrivFunn(funn)
	}
	return k.lagre(b)
}

func (k *kontekst) angre(args []string) error {
	fs := nyeFlagg("angre", false)
	ja := fs.Bool("ja", false, "bekreft at siste transaksjon skal fjernes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	if len(b.Transaksjoner) == 0 {
		return errors.New("ingen transaksjoner å angre")
	}
	siste := b.Transaksjoner[len(b.Transaksjoner)-1]
	if !*ja {
		fmt.Fprintf(k.ut, "Siste transaksjon er %d (%s): %s\nKjør med --ja for å fjerne den. Rettelser av ført historikk bør normalt gjøres med en ny transaksjon.\n", siste.Nr, siste.Dato.Norsk(), b.Beskriv(siste))
		return nil
	}
	if _, err := b.AngreSiste(); err != nil {
		return err
	}
	if err := k.lagre(b); err != nil {
		return err
	}
	fmt.Fprintf(k.ut, "Fjernet transaksjon %d\n", siste.Nr)
	return nil
}

// ---------------------------------------------------------------------------
// Utskrift
// ---------------------------------------------------------------------------

func (k *kontekst) vis(args []string) error {
	fs := nyeFlagg("vis", false)
	per := fs.datoVerdi("per", "vis boken per denne datoen")
	offentlig := fs.Bool("offentlig", false, "utelat digital adresse (§ 4-6)")
	somJSON := fs.Bool("json", false, "skriv som JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	o, err := b.Oversikt(*per, *offentlig)
	if err != nil {
		return err
	}
	if *somJSON {
		return skrivJSON(k.ut, o)
	}
	o.SkrivTekst(k.ut)
	return nil
}

func skrivJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func (k *kontekst) historikk(args []string) error {
	fs := nyeFlagg("historikk", false)
	eier := fs.String("aksjeeier", "", "bare transaksjoner som berører denne aksjeeieren")
	if err := fs.Parse(args); err != nil {
		return err
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	b.SkrivHistorikk(k.ut, *eier)
	return nil
}

func (k *kontekst) melding(args []string) error {
	fs := nyeFlagg("melding", false)
	per := fs.datoVerdi("per", "beholdning per dato (standard meldingens dato)")
	dato := fs.datoVerdi("dato", "meldingens dato (standard i dag)")
	if len(args) == 0 {
		return errors.New("bruk: aksjebok melding ID [--per DATO]")
	}
	id := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if dato.IsZero() {
		*dato = bok.IDag()
	}
	if per.IsZero() {
		*per = *dato
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	m, err := b.Melding(id, *per, *dato)
	if err != nil {
		return err
	}
	fmt.Fprint(k.ut, m)
	return nil
}

func (k *kontekst) valider(args []string) error {
	fs := nyeFlagg("valider", false)
	dato := fs.datoVerdi("dato", "kontrolldato (standard i dag)")
	somJSON := fs.Bool("json", false, "skriv som JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if dato.IsZero() {
		*dato = bok.IDag()
	}
	b, err := bok.LesFil(k.fil)
	var funn []bok.Funn
	if err != nil {
		// Les filen uten kontroll for å kunne rapportere.
		funn = []bok.Funn{{Alvor: bok.Feil, Melding: err.Error()}}
	} else {
		funn = b.Valider(*dato)
	}
	if *somJSON {
		if funn == nil {
			funn = []bok.Funn{}
		}
		if err := skrivJSON(k.ut, funn); err != nil {
			return err
		}
	} else if len(funn) == 0 {
		fmt.Fprintln(k.ut, "Ingen avvik funnet.")
	} else {
		for _, f := range funn {
			fmt.Fprintln(k.ut, f.String())
		}
	}
	if bok.HarFeil(funn) {
		return errors.New("aksjeeierboken har feil")
	}
	return nil
}

func (k *kontekst) eksport(args []string) error {
	fs := nyeFlagg("eksport", false)
	utfil := fs.String("o", "", "skriv til fil i stedet for standard ut")
	oversikt := fs.Bool("oversikt", false, "eksporter utregnet aksjeeierbok (beholdninger) i stedet for hele loggen")
	per := fs.datoVerdi("per", "dato for --oversikt")
	offentlig := fs.Bool("offentlig", false, "utelat digital adresse (§ 4-6)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	b, err := k.les()
	if err != nil {
		return err
	}
	w := k.ut
	if *utfil != "" {
		f, err := os.Create(*utfil)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	if *oversikt {
		o, err := b.Oversikt(*per, *offentlig)
		if err != nil {
			return err
		}
		return skrivJSON(w, o)
	}
	if *offentlig {
		for i := range b.Aksjeeiere {
			b.Aksjeeiere[i].DigitalAdresse = ""
		}
	}
	return b.Skriv(w)
}

func (k *kontekst) importer(args []string) error {
	fs := nyeFlagg("import", false)
	erstatt := fs.Bool("erstatt", false, "overskriv eksisterende aksjebokfil")
	if len(args) == 0 {
		return errors.New("bruk: aksjebok import FIL.json [--erstatt]")
	}
	kilde := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	r, err := apne(kilde)
	if err != nil {
		return err
	}
	defer r.Close()
	b, err := bok.Les(r)
	if err != nil {
		return fmt.Errorf("importen er avvist: %w", err)
	}
	if _, err := os.Stat(k.fil); err == nil && !*erstatt {
		return fmt.Errorf("%s finnes allerede; bruk --erstatt for å overskrive", k.fil)
	}
	if err := k.lagre(b); err != nil {
		return err
	}
	fmt.Fprintf(k.ut, "Importerte %s: %d aksjeeiere, %d transaksjoner.\n", b.Selskap.Navn, len(b.Aksjeeiere), len(b.Transaksjoner))
	funn := b.Valider(bok.IDag())
	if len(funn) > 0 {
		fmt.Fprintln(k.ut, "Kontroll:")
		k.skrivFunn(funn)
	}
	return nil
}
