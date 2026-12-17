package bok

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"sort"
	"strings"
)

// Regelbrudd er en feil som skyldes at en transaksjon strider mot loven eller
// vedtektene. Transaksjonen blir da ikke ført.
type Regelbrudd struct {
	Hjemmel string
	Melding string
}

func (r *Regelbrudd) Error() string {
	if r.Hjemmel == "" {
		return r.Melding
	}
	return "aksjeloven " + r.Hjemmel + ": " + r.Melding
}

func brudd(hjemmel, format string, args ...any) error {
	return &Regelbrudd{Hjemmel: hjemmel, Melding: fmt.Sprintf(format, args...)}
}

// Alvor for et funn.
type Alvor string

const (
	Feil     Alvor = "FEIL"
	Advarsel Alvor = "ADVARSEL"
	Info     Alvor = "INFO"
)

// Funn er en merknad fra kontrollen. Feil betyr at boken ikke oppfyller loven,
// advarsel at noe må følges opp eller ikke kan kontrolleres automatisk.
type Funn struct {
	Alvor       Alvor  `json:"alvor"`
	Hjemmel     string `json:"hjemmel,omitempty"`
	Melding     string `json:"melding"`
	Transaksjon int    `json:"transaksjon,omitempty"`
}

func (f Funn) String() string {
	s := string(f.Alvor)
	if f.Transaksjon > 0 {
		s += fmt.Sprintf(" [tx %d]", f.Transaksjon)
	}
	if f.Hjemmel != "" {
		s += " (asl. " + f.Hjemmel + ")"
	}
	return s + ": " + f.Melding
}

// Post er et sammenhengende sett aksjer med samme eier og egenskaper.
type Post struct {
	Fra, Til int64
	Eier     string
	Klasse   string
	Pant     []string
	Ervervet Dato
	Innfort  Dato
}

func (p Post) Antall() int64 { return p.Til - p.Fra + 1 }

func (p Post) sammeRettigheter(q Post) bool {
	return p.Eier == q.Eier && p.Klasse == q.Klasse && slices.Equal(p.Pant, q.Pant)
}

func (p Post) sammeInnhold(q Post) bool {
	return p.sammeRettigheter(q) && p.Ervervet == q.Ervervet && p.Innfort == q.Innfort
}

// AktivtPant er en innført pantsettelse.
type AktivtPant struct {
	Pantsettelse
	Innfort Dato
	Nr      int
}

// FullmaktStatus er en registrert fullmakt og hvor mye av den som er brukt.
type FullmaktStatus struct {
	Fullmakt
	Registrert Dato
	Brukt      Belop
}

// InnfortAnmerkning er en anmerkning med dato.
type InnfortAnmerkning struct {
	Anmerkning
	Dato Dato
	Nr   int
}

// Tilstand er aksjeeierboken slik den står etter et sett transaksjoner.
type Tilstand struct {
	Per            Dato
	Stiftet        bool
	Stiftelsesdato Dato
	Vedtekter      Vedtekter
	Palydende      Belop
	Pant           map[string]*AktivtPant
	Fullmakter     map[string]*FullmaktStatus
	Anmerkninger   []InnfortAnmerkning
	Funn           []Funn
	// Dato for første erverv av egne aksjer etter § 9-6 mens beholdningen
	// gjør at aksjekapitalen fratrukket egne aksjer er under minstekravet.
	EgneUnntakFra Dato

	poster    []Post
	hoyesteNr int64
	pantIDer  map[string]bool
	bok       *Aksjebok
	tx        *Transaksjon
}

func nyTilstand(b *Aksjebok) *Tilstand {
	return &Tilstand{
		Pant:       map[string]*AktivtPant{},
		Fullmakter: map[string]*FullmaktStatus{},
		pantIDer:   map[string]bool{},
		bok:        b,
	}
}

// Poster gir en kopi av alle aksjeposter sortert på aksjenummer.
func (s *Tilstand) Poster() []Post {
	ut := make([]Post, len(s.poster))
	for i, p := range s.poster {
		p.Pant = slices.Clone(p.Pant)
		ut[i] = p
	}
	return ut
}

// AntallAksjer i selskapet.
func (s *Tilstand) AntallAksjer() int64 {
	var n int64
	for _, p := range s.poster {
		n += p.Antall()
	}
	return n
}

// Aksjekapital er antall aksjer ganger pålydende.
func (s *Tilstand) Aksjekapital() Belop { return s.Palydende.mustGange(s.AntallAksjer()) }

// Beholdning gir antall aksjer en aksjeeier har. Tom klasse betyr alle klasser.
func (s *Tilstand) Beholdning(eier, klasse string) int64 {
	var n int64
	for _, p := range s.poster {
		if p.Eier == eier && (klasse == "" || p.Klasse == klasse) {
			n += p.Antall()
		}
	}
	return n
}

// EgneAksjer er selskapets beholdning av egne aksjer.
func (s *Tilstand) EgneAksjer() int64 { return s.Beholdning(SelskapetID, "") }

// HoyesteNr er det høyeste aksjenummeret som er brukt.
func (s *Tilstand) HoyesteNr() int64 { return s.hoyesteNr }

func (s *Tilstand) funn(alvor Alvor, hjemmel, format string, args ...any) {
	nr := 0
	if s.tx != nil {
		nr = s.tx.Nr
	}
	s.Funn = append(s.Funn, Funn{Alvor: alvor, Hjemmel: hjemmel, Melding: fmt.Sprintf(format, args...), Transaksjon: nr})
}

func (s *Tilstand) navn(id string) string {
	if a, ok := s.bok.Eier(id); ok {
		return a.Navn
	}
	return id
}

func (s *Tilstand) krevAksjeeier(id string, tillatSelskapet bool) error {
	if id == "" {
		return errors.New("aksjeeier mangler")
	}
	if id == SelskapetID {
		if !tillatSelskapet {
			return errors.New("selskapet kan ikke være part her")
		}
		return nil
	}
	if _, ok := s.bok.Eier(id); !ok {
		return fmt.Errorf("ukjent aksjeeier %q; legg den inn i aksjeeierregisteret først", id)
	}
	return nil
}

func (s *Tilstand) sjekkKlasse(k string) error {
	if len(s.Vedtekter.Aksjeklasser) == 0 {
		if k != "" {
			return brudd("§ 4-1 første ledd", "vedtektene har ikke aksjeklasser, men klasse %q er oppgitt", k)
		}
		return nil
	}
	if k == "" {
		return brudd("§ 4-1 første ledd", "selskapet har flere aksjeklasser; oppgi klasse")
	}
	if _, ok := s.Vedtekter.klasse(k); !ok {
		return brudd("§ 4-1 første ledd", "aksjeklasse %q finnes ikke i vedtektene", k)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Operasjoner på poster
// ---------------------------------------------------------------------------

func (s *Tilstand) finn(n int64) int {
	i := sort.Search(len(s.poster), func(i int) bool { return s.poster[i].Til >= n })
	if i < len(s.poster) && s.poster[i].Fra <= n {
		return i
	}
	return -1
}

// kutt sørger for at en post begynner ved aksje n.
func (s *Tilstand) kutt(n int64) {
	i := s.finn(n)
	if i < 0 || s.poster[i].Fra == n {
		return
	}
	a, b := s.poster[i], s.poster[i]
	a.Til = n - 1
	b.Fra = n
	a.Pant, b.Pant = slices.Clone(a.Pant), slices.Clone(b.Pant)
	s.poster = slices.Replace(s.poster, i, i+1, a, b)
}

// velg gir indeksene til postene som utgjør nøyaktig de oppgitte aksjene.
func (s *Tilstand) velg(aksjer Aksjenumre) ([]int, error) {
	if len(aksjer) == 0 {
		return nil, errors.New("ingen aksjer er oppgitt")
	}
	for _, iv := range aksjer {
		s.kutt(iv.Fra)
		s.kutt(iv.Til + 1)
	}
	var idx []int
	var mangler Aksjenumre
	for _, iv := range aksjer {
		i := sort.Search(len(s.poster), func(i int) bool { return s.poster[i].Fra >= iv.Fra })
		neste := iv.Fra
		for ; i < len(s.poster) && s.poster[i].Fra <= iv.Til; i++ {
			if s.poster[i].Fra > neste {
				mangler = append(mangler, Intervall{neste, s.poster[i].Fra - 1})
			}
			idx = append(idx, i)
			neste = s.poster[i].Til + 1
		}
		if neste <= iv.Til {
			mangler = append(mangler, Intervall{neste, iv.Til})
		}
	}
	if len(mangler) > 0 {
		return nil, fmt.Errorf("aksje(r) %s finnes ikke", mangler)
	}
	return idx, nil
}

func (s *Tilstand) krevEier(idx []int, eier string) error {
	var feil Aksjenumre
	for _, i := range idx {
		if s.poster[i].Eier != eier {
			feil = append(feil, Intervall{s.poster[i].Fra, s.poster[i].Til})
		}
	}
	if len(feil) > 0 {
		feil, _ = feil.normaliser()
		return fmt.Errorf("aksje(r) %s eies ikke av %s", feil, s.navn(eier))
	}
	return nil
}

func (s *Tilstand) slaSammen() {
	if len(s.poster) < 2 {
		return
	}
	ut := s.poster[:1]
	for _, p := range s.poster[1:] {
		siste := &ut[len(ut)-1]
		if siste.Til+1 == p.Fra && siste.sammeInnhold(p) {
			siste.Til = p.Til
			continue
		}
		ut = append(ut, p)
	}
	s.poster = ut
}

func (s *Tilstand) utsted(eier, klasse string, antall int64) (Aksjenumre, error) {
	if antall <= 0 {
		return nil, errors.New("antall aksjer må være større enn null")
	}
	if s.hoyesteNr > math.MaxInt64-antall {
		return nil, errors.New("for mange aksjer")
	}
	fra := s.hoyesteNr + 1
	til := fra + antall - 1
	s.poster = append(s.poster, Post{Fra: fra, Til: til, Eier: eier, Klasse: klasse, Ervervet: s.tx.Dato, Innfort: s.tx.Dato})
	s.hoyesteNr = til
	s.slaSammen()
	return Aksjenumre{{fra, til}}, nil
}

func (s *Tilstand) sjekkKapital(antall int64, palydende Belop) error {
	k, err := palydende.Gange(antall)
	if err != nil {
		return err
	}
	if k < MinsteAksjekapital {
		return brudd("§ 3-1 første ledd", "aksjekapitalen blir %s kr, men skal være minst %s kr", k.Visning(), MinsteAksjekapital.Visning())
	}
	return nil
}

func (s *Tilstand) nullstillEgneUnntak() {
	if s.EgneAksjer() == 0 {
		s.EgneUnntakFra = Dato{}
	}
}

// ---------------------------------------------------------------------------
// Avspilling
// ---------------------------------------------------------------------------

func (t *Transaksjon) detaljer() (int, bool) {
	n := 0
	riktig := false
	sjekk := func(satt bool, typer ...Type) {
		if satt {
			n++
			if slices.Contains(typer, t.Type) {
				riktig = true
			}
		}
	}
	sjekk(t.Stiftelse != nil, TStiftelse)
	sjekk(t.Overdragelse != nil, TOverdragelse)
	sjekk(t.Emisjon != nil, TEmisjon)
	sjekk(t.Fondsemisjon != nil, TFondsemisjon)
	sjekk(t.Splitt != nil, TSplitt, TSpleis)
	sjekk(t.Nedsetting != nil, TNedsetting)
	sjekk(t.Pant != nil, TPant)
	sjekk(t.PantSlettet != nil, TPantSlettet)
	sjekk(t.Fullmakt != nil, TFullmakt)
	sjekk(t.Klassebytte != nil, TKlassebytte)
	sjekk(t.Vedtektsendring != nil, TVedtektsendring)
	sjekk(t.Renummerering != nil, TRenummerering)
	sjekk(t.Anmerkning != nil, TAnmerkning)
	return n, riktig
}

func (s *Tilstand) utfor(t *Transaksjon) error {
	s.tx = t
	defer func() { s.tx = nil }()
	if t.Dato.IsZero() {
		return errors.New("dato mangler")
	}
	if n, riktig := t.detaljer(); n != 1 || !riktig {
		return fmt.Errorf("transaksjon av type %q må ha nøyaktig ett detaljfelt, og det skal svare til typen", t.Type)
	}
	if t.Type != TStiftelse && !s.Stiftet {
		return errors.New("første transaksjon må være stiftelse")
	}
	var err error
	switch t.Type {
	case TStiftelse:
		err = s.stiftelse(t)
	case TOverdragelse:
		err = s.overdragelse(t)
	case TEmisjon:
		err = s.emisjon(t)
	case TFondsemisjon:
		err = s.fondsemisjon(t)
	case TSplitt:
		err = s.splitt(t)
	case TSpleis:
		err = s.spleis(t)
	case TNedsetting:
		err = s.nedsetting(t)
	case TPant:
		err = s.pant(t)
	case TPantSlettet:
		err = s.pantSlettet(t)
	case TFullmakt:
		err = s.fullmakt(t)
	case TKlassebytte:
		err = s.klassebytte(t)
	case TVedtektsendring:
		err = s.vedtektsendring(t)
	case TRenummerering:
		err = s.renummerering()
	case TAnmerkning:
		err = s.anmerkning(t)
	default:
		err = fmt.Errorf("ukjent transaksjonstype %q", t.Type)
	}
	if err != nil {
		return err
	}
	s.slaSammen()
	s.Per = t.Dato
	return nil
}

func sjekkVedtekter(v Vedtekter) error {
	sett := map[string]bool{}
	for _, k := range v.Aksjeklasser {
		if strings.TrimSpace(k.Kode) == "" {
			return brudd("§ 4-1 første ledd", "aksjeklasse uten kode")
		}
		if sett[k.Kode] {
			return brudd("§ 4-1 første ledd", "aksjeklasse %q er oppgitt to ganger", k.Kode)
		}
		sett[k.Kode] = true
	}
	return nil
}

func krevBeslutning(beslutning, dato Dato) error {
	if beslutning.IsZero() {
		return errors.New("beslutningsdato mangler")
	}
	if beslutning.Etter(dato) {
		return fmt.Errorf("beslutningsdato %s er etter innføringsdatoen %s", beslutning.Norsk(), dato.Norsk())
	}
	return nil
}

// --- Stiftelse --------------------------------------------------------------

func (s *Tilstand) stiftelse(t *Transaksjon) error {
	st := t.Stiftelse
	if s.Stiftet {
		return errors.New("selskapet er allerede stiftet")
	}
	if st.Palydende <= 0 {
		return brudd("§ 2-2 første ledd nr. 4", "aksjenes pålydende må være større enn null")
	}
	if err := sjekkVedtekter(st.Vedtekter); err != nil {
		return err
	}
	if len(st.Tegninger) == 0 {
		return errors.New("stiftelsen må ha minst én tegning")
	}
	s.Vedtekter = st.Vedtekter
	s.Palydende = st.Palydende
	for i := range st.Tegninger {
		tg := &st.Tegninger[i]
		if err := s.krevAksjeeier(tg.Aksjeeier, false); err != nil {
			if tg.Aksjeeier == SelskapetID {
				return brudd("§ 9-1 første ledd", "selskapet kan ikke tegne egne aksjer")
			}
			return err
		}
		if err := s.sjekkKlasse(tg.Klasse); err != nil {
			return err
		}
		if tg.Kurs == 0 {
			tg.Kurs = st.Palydende
		}
		if tg.Kurs < st.Palydende {
			return brudd("§ 2-12 første ledd", "aksjeinnskudd kan ikke være lavere enn pålydende (%s kr), men %s tegner til %s kr", st.Palydende.Visning(), s.navn(tg.Aksjeeier), tg.Kurs.Visning())
		}
		a, err := s.utsted(tg.Aksjeeier, tg.Klasse, tg.Antall)
		if err != nil {
			return err
		}
		tg.Aksjer = a
	}
	if err := s.sjekkKapital(s.AntallAksjer(), s.Palydende); err != nil {
		return err
	}
	s.Stiftet = true
	s.Stiftelsesdato = t.Dato
	if st.Vedtekter.Verdipapirsentral != "" {
		s.funn(Advarsel, "§ 4-4", "aksjene er registrert i verdipapirsentral (%s); da gjelder allmennaksjelovens regler om aksjeeierregister, ikke aksjeeierbok", st.Vedtekter.Verdipapirsentral)
	}
	return nil
}

// --- Overdragelse -----------------------------------------------------------

var gyldigeGrunnlag = []string{GrunnlagSalg, GrunnlagGave, GrunnlagArv, GrunnlagSkifte, GrunnlagTvangssalg,
	GrunnlagTvangsinndrivelse, GrunnlagFusjon, GrunnlagFisjon, GrunnlagInnlosning, GrunnlagAnnet}

func (s *Tilstand) overdragelse(t *Transaksjon) error {
	o := t.Overdragelse
	if err := s.krevAksjeeier(o.Fra, true); err != nil {
		return fmt.Errorf("avhender: %w", err)
	}
	if err := s.krevAksjeeier(o.Til, true); err != nil {
		return fmt.Errorf("erverver: %w", err)
	}
	if o.Fra == o.Til {
		return errors.New("avhender og erverver er samme aksjeeier")
	}
	if o.Grunnlag == "" {
		o.Grunnlag = GrunnlagSalg
	}
	if !slices.Contains(gyldigeGrunnlag, o.Grunnlag) {
		return fmt.Errorf("ukjent grunnlag %q (gyldige: %s)", o.Grunnlag, strings.Join(gyldigeGrunnlag, ", "))
	}
	idx, err := s.velg(o.Aksjer)
	if err != nil {
		return err
	}
	if err := s.krevEier(idx, o.Fra); err != nil {
		return err
	}
	avtale := o.Avtaledato
	if avtale.IsZero() {
		avtale = t.Dato
	}
	meldt := o.Meldt
	if meldt.IsZero() {
		meldt = avtale
	}
	if avtale.Etter(t.Dato) {
		return fmt.Errorf("ervervet (%s) kan ikke innføres før det har skjedd (%s)", avtale.Norsk(), t.Dato.Norsk())
	}
	if meldt.Foer(avtale) {
		return fmt.Errorf("meldingsdato %s er før avtaledato %s", meldt.Norsk(), avtale.Norsk())
	}
	if meldt.Etter(t.Dato) {
		return brudd("§ 4-7 første ledd", "ervervet kan ikke innføres før det er meldt til selskapet (meldt %s)", meldt.Norsk())
	}

	if err := s.sjekkSamtykke(t, o, meldt); err != nil {
		return err
	}
	if err := s.sjekkForkjopsrett(t, o, meldt); err != nil {
		return err
	}
	antall := int64(0)
	for _, i := range idx {
		antall += s.poster[i].Antall()
	}
	if o.Til == SelskapetID {
		if err := s.ervervEgne(o, antall, avtale); err != nil {
			return err
		}
	}
	for _, i := range idx {
		s.poster[i].Eier = o.Til
		s.poster[i].Ervervet = avtale
		s.poster[i].Innfort = t.Dato
	}
	if o.Fra == SelskapetID {
		s.nullstillEgneUnntak()
	}
	return nil
}

func (s *Tilstand) sjekkSamtykke(t *Transaksjon, o *Overdragelse, meldt Dato) error {
	if o.Samtykke != nil && o.Samtykke.Status == SamtykkeNektet {
		return brudd("§ 4-7 første ledd, jf. § 4-17", "samtykke er nektet; erververen kan ikke innføres i aksjeeierboken")
	}
	if o.Til == SelskapetID || !s.Vedtekter.KreverSamtykke() {
		return nil
	}
	if o.Samtykke == nil {
		return brudd("§ 4-15 annet ledd", "ervervet krever samtykke fra selskapet (styret) fordi vedtektene ikke har fritatt fra samtykke; oppgi samtykke")
	}
	switch o.Samtykke.Status {
	case SamtykkeGitt:
		if o.Samtykke.Dato.IsZero() {
			return brudd("§ 4-16", "dato for samtykket mangler")
		}
		if o.Samtykke.Dato.Etter(t.Dato) {
			return brudd("§ 4-16", "samtykket (%s) er gitt etter innføringsdatoen", o.Samtykke.Dato.Norsk())
		}
	case SamtykkeAnsettGitt:
		frist := meldt.PlussMaaneder(2)
		if t.Dato.Foer(frist) {
			return brudd("§ 4-16 fjerde ledd", "samtykke anses først gitt når det ikke er nektet innen to måneder etter melding (tidligst %s)", frist.Norsk())
		}
	default:
		return fmt.Errorf("ukjent samtykkestatus %q (gitt, ansett_gitt, nektet)", o.Samtykke.Status)
	}
	return nil
}

func (s *Tilstand) sjekkForkjopsrett(t *Transaksjon, o *Overdragelse, meldt Dato) error {
	if !s.Vedtekter.HarForkjopsrett() {
		return nil
	}
	if o.Forkjopsrett == nil {
		return brudd("§ 4-19 og § 4-21", "aksjeeierne har forkjøpsrett ved ethvert eierskifte; oppgi hvordan den er avklart (frafalt, utlopt, unntatt eller utovd)")
	}
	switch o.Forkjopsrett.Status {
	case ForkjopFrafalt, ForkjopUnntatt:
		if o.Forkjopsrett.Status == ForkjopUnntatt && !slices.Contains([]string{GrunnlagArv, GrunnlagGave, GrunnlagSkifte, GrunnlagSalg, GrunnlagAnnet}, o.Grunnlag) {
			s.funn(Advarsel, "§ 4-21 annet ledd", "unntaket gjelder erverver som er avhenderens personlig nærstående eller slektning i rett linje; kontroller grunnlaget")
		}
	case ForkjopUtlopt:
		frist := meldt.PlussMaaneder(2)
		if t.Dato.Foer(frist) {
			return brudd("§ 4-23 første ledd", "forkjøpsretten kan gjøres gjeldende i to måneder fra selskapet fikk melding om eierskiftet; tidligst %s", frist.Norsk())
		}
	case ForkjopUtovd:
		if o.Til == SelskapetID || s.Beholdning(o.Til, "") == 0 {
			s.funn(Advarsel, "§ 4-19", "%s er ikke aksjeeier; etter loven har bare aksjeeierne forkjøpsrett, med mindre vedtektene gir andre slik rett", s.navn(o.Til))
		}
	default:
		return fmt.Errorf("ukjent status for forkjøpsrett %q (frafalt, utlopt, unntatt, utovd)", o.Forkjopsrett.Status)
	}
	return nil
}

func (s *Tilstand) ervervEgne(o *Overdragelse, antall int64, avtale Dato) error {
	nominelt := s.Palydende.mustGange(antall)
	egneEtter := s.EgneAksjer() + antall
	rest := s.Aksjekapital() - s.Palydende.mustGange(egneEtter)
	if o.Fullmakt == "" {
		if !slices.Contains([]string{GrunnlagGave, GrunnlagTvangsinndrivelse, GrunnlagFusjon, GrunnlagFisjon, GrunnlagInnlosning}, o.Grunnlag) {
			return brudd("§ 9-4 første ledd", "selskapet kan bare erverve egne aksjer med fullmakt fra generalforsamlingen (oppgi fullmakt), eller etter unntakene i § 9-6 første ledd (grunnlag gave, tvangsinndrivelse, fusjon, fisjon eller innlosning)")
		}
		if rest < MinsteAksjekapital {
			if s.EgneUnntakFra.IsZero() {
				s.EgneUnntakFra = avtale
			}
			s.funn(Advarsel, "§ 9-6 annet ledd", "aksjekapitalen fratrukket egne aksjer er %s kr; aksjene må avhendes eller slettes senest %s", rest.Visning(), s.EgneUnntakFra.PlussMaaneder(24).Norsk())
		}
		return nil
	}
	f, ok := s.Fullmakter[o.Fullmakt]
	if !ok {
		return fmt.Errorf("ukjent fullmakt %q", o.Fullmakt)
	}
	if f.Type != FullmaktEgneAksjer {
		return fmt.Errorf("fullmakt %q gjelder ikke erverv av egne aksjer", f.ID)
	}
	if avtale.Foer(f.Registrert) {
		return brudd("§ 9-4 fjerde ledd", "fullmakten må være registrert i Foretaksregisteret (%s) før aksjer kan erverves", f.Registrert.Norsk())
	}
	if avtale.Etter(f.Utloper) {
		return brudd("§ 9-4 annet ledd", "fullmakt %q utløp %s", f.ID, f.Utloper.Norsk())
	}
	if f.Brukt+nominelt > f.MaksPalydende {
		return brudd("§ 9-4 annet ledd", "ervervet gjør at samlet pålydende ervervet etter fullmakten blir %s kr, mer enn grensen på %s kr", (f.Brukt + nominelt).Visning(), f.MaksPalydende.Visning())
	}
	if f.MinPris > 0 && o.VederlagPerAksje < f.MinPris {
		return brudd("§ 9-4 annet ledd", "vederlaget %s kr per aksje er lavere enn fullmaktens minstepris %s kr", o.VederlagPerAksje.Visning(), f.MinPris.Visning())
	}
	if f.MaksPris > 0 && o.VederlagPerAksje > f.MaksPris {
		return brudd("§ 9-4 annet ledd", "vederlaget %s kr per aksje er høyere enn fullmaktens høyeste pris %s kr", o.VederlagPerAksje.Visning(), f.MaksPris.Visning())
	}
	if rest < MinsteAksjekapital {
		return brudd("§ 9-2 annet ledd", "aksjekapitalen fratrukket egne aksjer blir %s kr, under minstekravet på %s kr", rest.Visning(), MinsteAksjekapital.Visning())
	}
	f.Brukt += nominelt
	s.funn(Info, "§ 9-3", "vederlaget må ligge innenfor det selskapet kan dele ut som utbytte (§ 8-1); dette kontrolleres ikke av programmet")
	return nil
}

// --- Emisjon ----------------------------------------------------------------

func (s *Tilstand) emisjon(t *Transaksjon) error {
	e := t.Emisjon
	if err := krevBeslutning(e.Beslutningsdato, t.Dato); err != nil {
		return err
	}
	if e.Palydende != 0 && e.Palydende != s.Palydende {
		return brudd("§ 3-1 annet ledd", "aksjene skal lyde på samme beløp; gjeldende pålydende er %s kr", s.Palydende.Visning())
	}
	if e.Kurs == 0 {
		return errors.New("tegningskurs (kurs) mangler")
	}
	if e.Kurs < s.Palydende {
		return brudd("§ 10-12 fjerde ledd, jf. § 2-12 første ledd", "tegningskursen %s kr er lavere enn pålydende %s kr", e.Kurs.Visning(), s.Palydende.Visning())
	}
	if e.Innskudd == "" {
		e.Innskudd = InnskuddPenger
	}
	if !slices.Contains([]string{InnskuddPenger, InnskuddTing, InnskuddMotregne}, e.Innskudd) {
		return fmt.Errorf("ukjent innskuddsform %q (penger, tingsinnskudd, motregning)", e.Innskudd)
	}
	if !e.Tegningsfrist.IsZero() {
		if e.Tegningsfrist.Foer(e.Beslutningsdato) {
			return errors.New("tegningsfristen er før beslutningen")
		}
		if e.Fullmakt == "" && e.Tegningsfrist.Etter(e.Beslutningsdato.PlussMaaneder(3)) {
			return brudd("§ 10-1 annet ledd nr. 5", "tegningsfristen kan ikke være lenger enn tre måneder fra generalforsamlingens beslutning (senest %s)", e.Beslutningsdato.PlussMaaneder(3).Norsk())
		}
		if !e.MeldtForetaksregisteret.IsZero() && e.MeldtForetaksregisteret.Etter(e.Tegningsfrist.PlussMaaneder(3)) {
			return brudd("§ 10-9 første ledd", "kapitalforhøyelsen må meldes til Foretaksregisteret innen tre måneder etter tegningsfristen (senest %s)", e.Tegningsfrist.PlussMaaneder(3).Norsk())
		}
	}
	if !e.MeldtForetaksregisteret.IsZero() && e.MeldtForetaksregisteret.Etter(t.Dato) {
		return errors.New("registreringsdatoen kan ikke være før kapitalforhøyelsen er meldt")
	}
	if len(e.Tegninger) == 0 {
		return errors.New("emisjonen har ingen tegninger")
	}
	var total int64
	for i := range e.Tegninger {
		tg := &e.Tegninger[i]
		if tg.Aksjeeier == SelskapetID {
			return brudd("§ 9-1 første ledd", "selskapet kan ikke tegne egne aksjer")
		}
		if err := s.krevAksjeeier(tg.Aksjeeier, false); err != nil {
			return err
		}
		if tg.Klasse == "" {
			tg.Klasse = e.Klasse
		}
		if err := s.sjekkKlasse(tg.Klasse); err != nil {
			return err
		}
		if tg.Kurs != 0 && tg.Kurs != e.Kurs {
			return fmt.Errorf("%s har annen kurs enn emisjonskursen; alle tegner til samme kurs", s.navn(tg.Aksjeeier))
		}
		if tg.Antall <= 0 {
			return errors.New("antall aksjer må være større enn null")
		}
		total += tg.Antall
	}
	nominelt, err := s.Palydende.Gange(total)
	if err != nil {
		return err
	}
	var f *FullmaktStatus
	if e.Fullmakt != "" {
		var ok bool
		if f, ok = s.Fullmakter[e.Fullmakt]; !ok {
			return fmt.Errorf("ukjent fullmakt %q", e.Fullmakt)
		}
		if f.Type != FullmaktKapitalforhoyelse {
			return fmt.Errorf("fullmakt %q gjelder ikke kapitalforhøyelse", f.ID)
		}
		if e.Beslutningsdato.Foer(f.Registrert) || e.Beslutningsdato.Etter(f.Utloper) {
			return brudd("§ 10-14", "styrets beslutning (%s) ligger utenfor fullmaktens gyldighet (%s–%s)", e.Beslutningsdato.Norsk(), f.Registrert.Norsk(), f.Utloper.Norsk())
		}
		if f.Brukt+nominelt > f.MaksPalydende {
			return brudd("§ 10-14 annet ledd nr. 1", "samlet forhøyelse etter fullmakten blir %s kr, mer enn %s kr", (f.Brukt + nominelt).Visning(), f.MaksPalydende.Visning())
		}
		if e.FortrinnsrettFraveket && !f.FortrinnsrettKanFravikes {
			return brudd("§ 10-14 annet ledd nr. 3", "fullmakten gir ikke adgang til å fravike aksjeeiernes fortrinnsrett")
		}
		if e.Innskudd != InnskuddPenger && !f.Tingsinnskudd {
			return brudd("§ 10-14 annet ledd nr. 4", "fullmakten omfatter ikke innskudd i annet enn penger")
		}
	}
	if e.Innskudd == InnskuddPenger && !e.FortrinnsrettFraveket {
		if err := s.sjekkFortrinnsrett(e); err != nil {
			return err
		}
	}
	for i := range e.Tegninger {
		tg := &e.Tegninger[i]
		a, err := s.utsted(tg.Aksjeeier, tg.Klasse, tg.Antall)
		if err != nil {
			return err
		}
		tg.Aksjer = a
	}
	if f != nil {
		f.Brukt += nominelt
	}
	return nil
}

// sjekkFortrinnsrett kontrollerer § 10-4 ved kontantemisjon.
func (s *Tilstand) sjekkFortrinnsrett(e *Emisjon) error {
	innenKlasse := s.Vedtekter.FortrinnsrettInnenKlasse && len(s.Vedtekter.Aksjeklasser) > 0
	gruppe := func(tg Tegning) string {
		if innenKlasse {
			return tg.Klasse
		}
		return ""
	}
	// Egne aksjer gir ikke fortrinnsrett.
	grunnlag := func(eier, klasse string) int64 {
		if eier == SelskapetID {
			return 0
		}
		return s.Beholdning(eier, klasse)
	}
	totalt := map[string]int64{} // per gruppe: eksisterende aksjer utenom egne
	for _, p := range s.poster {
		if p.Eier == SelskapetID {
			continue
		}
		k := ""
		if innenKlasse {
			k = p.Klasse
		}
		totalt[k] += p.Antall()
	}
	nye := map[string]int64{}
	tegnet := map[[2]string]int64{}
	for _, tg := range e.Tegninger {
		g := gruppe(tg)
		if grunnlag(tg.Aksjeeier, g) == 0 {
			hvor := ""
			if innenKlasse {
				hvor = fmt.Sprintf(" i klasse %s", g)
			}
			return brudd("§ 10-4 første ledd", "%s eier ikke aksjer%s og har ikke fortrinnsrett ved kontantemisjon; generalforsamlingen må fravike fortrinnsretten etter § 10-5 (fortrinnsrett_fraveket)", s.navn(tg.Aksjeeier), hvor)
		}
		nye[g] += tg.Antall
		tegnet[[2]string{g, tg.Aksjeeier}] += tg.Antall
	}
	var avvik []string
	for nokkel, n := range tegnet {
		g, eier := nokkel[0], nokkel[1]
		// Forholdsmessig andel, rundet opp.
		teller := new(big.Int).Mul(big.NewInt(nye[g]), big.NewInt(grunnlag(eier, g)))
		nevner := big.NewInt(totalt[g])
		andel := new(big.Int).Div(new(big.Int).Add(teller, new(big.Int).Sub(nevner, big.NewInt(1))), nevner)
		if big.NewInt(n).Cmp(andel) > 0 {
			avvik = append(avvik, fmt.Sprintf("%s tegnet %d, forholdsmessig %s", s.navn(eier), n, andel))
		}
	}
	if len(avvik) > 0 {
		sort.Strings(avvik)
		s.funn(Advarsel, "§ 10-4 tredje ledd", "tildelingen avviker fra forholdsmessig fortrinnsrett (%s); kontroller at aksjer som ikke ble tegnet, er fordelt etter § 10-4 tredje ledd", strings.Join(avvik, "; "))
	}
	return nil
}

// --- Fondsemisjon -----------------------------------------------------------

func (s *Tilstand) fondsemisjon(t *Transaksjon) error {
	f := t.Fondsemisjon
	if err := krevBeslutning(f.Beslutningsdato, t.Dato); err != nil {
		return err
	}
	harPal, harNye := f.NyPalydende != 0, f.NyeAksjer != nil
	if harPal == harNye {
		return brudd("§ 10-20 fjerde ledd nr. 2", "angi enten ny pålydende eller forholdet for nye aksjer")
	}
	f.Tildelinger = nil
	if harPal {
		if f.NyPalydende <= s.Palydende {
			return fmt.Errorf("ny pålydende (%s kr) må være høyere enn gjeldende (%s kr)", f.NyPalydende.Visning(), s.Palydende.Visning())
		}
		if _, err := f.NyPalydende.Gange(s.AntallAksjer()); err != nil {
			return err
		}
		s.Palydende = f.NyPalydende
		return nil
	}
	n, p := f.NyeAksjer.Nye, f.NyeAksjer.Per
	if n < 1 || p < 1 {
		return errors.New("forholdet for nye aksjer må være positive heltall")
	}
	type gruppe struct{ eier, klasse string }
	var rekkefolge []gruppe
	beholdning := map[gruppe]int64{}
	for _, post := range s.poster {
		g := gruppe{post.Eier, post.Klasse}
		if _, finnes := beholdning[g]; !finnes {
			rekkefolge = append(rekkefolge, g)
		}
		beholdning[g] += post.Antall()
	}
	var problemer []string
	for _, g := range rekkefolge {
		r := new(big.Int).Mul(big.NewInt(beholdning[g]), big.NewInt(n))
		if new(big.Int).Mod(r, big.NewInt(p)).Sign() != 0 {
			problemer = append(problemer, fmt.Sprintf("%s (%d aksjer)", s.navn(g.eier), beholdning[g]))
		}
	}
	if len(problemer) > 0 {
		return brudd("§ 10-23 første ledd", "nye aksjer skal tildeles i samme forhold som eksisterende aksjer, men følgende beholdninger gir ikke et helt antall nye aksjer med forholdet %d:%d: %s", n, p, strings.Join(problemer, ", "))
	}
	for _, g := range rekkefolge {
		antall := beholdning[g] * n / p
		if antall == 0 {
			continue
		}
		a, err := s.utsted(g.eier, g.klasse, antall)
		if err != nil {
			return err
		}
		f.Tildelinger = append(f.Tildelinger, Tildeling{Aksjeeier: g.eier, Klasse: g.klasse, Antall: antall, Aksjer: a})
	}
	return nil
}

// --- Splitt og spleis ---------------------------------------------------------

func (s *Tilstand) splitt(t *Transaksjon) error {
	sp := t.Splitt
	if err := krevBeslutning(sp.Beslutningsdato, t.Dato); err != nil {
		return err
	}
	k := sp.Faktor
	if k < 2 {
		return errors.New("faktoren må være minst 2")
	}
	if int64(s.Palydende)%k != 0 {
		return brudd("§ 3-1 annet ledd", "pålydende %s kr kan ikke deles på %d uten mer enn seks desimaler", s.Palydende.Visning(), k)
	}
	if s.hoyesteNr > math.MaxInt64/k {
		return errors.New("for mange aksjer etter splitt")
	}
	for i := range s.poster {
		s.poster[i].Fra = (s.poster[i].Fra-1)*k + 1
		s.poster[i].Til = s.poster[i].Til * k
	}
	s.hoyesteNr *= k
	s.Palydende = Belop(int64(s.Palydende) / k)
	return nil
}

func (s *Tilstand) spleis(t *Transaksjon) error {
	sp := t.Splitt
	if err := krevBeslutning(sp.Beslutningsdato, t.Dato); err != nil {
		return err
	}
	k := sp.Faktor
	if k < 2 {
		return errors.New("faktoren må være minst 2")
	}
	ny, err := s.Palydende.Gange(k)
	if err != nil {
		return err
	}
	// Slå sammen tilstøtende poster med samme rettigheter (datoene fra første post).
	var grove []Post
	for _, p := range s.poster {
		if n := len(grove); n > 0 && grove[n-1].Til+1 == p.Fra && grove[n-1].sammeRettigheter(p) {
			grove[n-1].Til = p.Til
			continue
		}
		grove = append(grove, p)
	}
	var problemer []string
	for _, p := range grove {
		if (p.Fra-1)%k != 0 || p.Til%k != 0 {
			problemer = append(problemer, fmt.Sprintf("%s (%d-%d)", s.navn(p.Eier), p.Fra, p.Til))
		}
	}
	if len(problemer) > 0 {
		return fmt.Errorf("spleis %d:1 krever at hver nye aksje dannes av %d aksjer i følge med samme eier, klasse og pant; disse postene går ikke opp: %s. Juster beholdningene med overdragelser (eller renummerer) først", k, k, strings.Join(problemer, ", "))
	}
	for i := range grove {
		grove[i].Fra = (grove[i].Fra-1)/k + 1
		grove[i].Til = grove[i].Til / k
	}
	s.poster = grove
	s.hoyesteNr = (s.hoyesteNr + k - 1) / k
	s.Palydende = ny
	return nil
}

// --- Nedsetting -------------------------------------------------------------

func (s *Tilstand) nedsetting(t *Transaksjon) error {
	n := t.Nedsetting
	if err := krevBeslutning(n.Beslutningsdato, t.Dato); err != nil {
		return err
	}
	if !slices.Contains([]string{FormalDekningTap, FormalUtdeling, FormalSlettEgne, FormalAvsetteFond}, n.Formal) {
		return brudd("§ 12-1 første ledd", "ukjent formål %q (dekning_tap, utdeling, sletting_egne_aksjer, fond)", n.Formal)
	}
	harPal, harAksjer := n.NyPalydende != 0, len(n.Aksjer) > 0
	if harPal == harAksjer {
		return brudd("§ 12-1 annet ledd", "angi enten ny pålydende eller hvilke aksjer som innløses/slettes")
	}
	if n.Formal == FormalDekningTap && n.UtdelingPerAksje > 0 {
		return brudd("§ 12-1 første ledd nr. 1", "nedsetting til dekning av tap kan ikke gi utdeling")
	}
	if n.Formal == FormalSlettEgne && !harAksjer {
		return errors.New("sletting av egne aksjer krever at aksjene oppgis")
	}
	if n.UtenKreditorvarsel {
		if !harAksjer {
			return brudd("§ 12-7 annet ledd", "unntaket fra kreditorvarsel gjelder bare innløsning av aksjer")
		}
		s.funn(Advarsel, "§ 12-7 annet ledd", "innløsning uten kreditorvarsel forutsetter vedtektsbestemt innløsning av aksjer utstedt etter at innløsningsregelen ble registrert, og at utdelingen ligger innenfor § 8-1")
	}
	if n.Formal != FormalDekningTap && !n.UtenKreditorvarsel {
		tidligst := n.Beslutningsdato.PlussDager(42)
		if t.Dato.Foer(tidligst) {
			return brudd("§ 12-6 nr. 1 og 3", "nedsettingen kan tidligst tre i kraft etter kreditorfristen på seks uker fra kunngjøringen (tidligst %s)", tidligst.Norsk())
		}
		if t.Dato.Etter(n.Beslutningsdato.PlussMaaneder(12)) {
			s.funn(Advarsel, "§ 12-6 nr. 5", "nedsettingen faller bort om melding om ikrafttredelse ikke er sendt senest ett år etter beslutningen (%s)", n.Beslutningsdato.PlussMaaneder(12).Norsk())
		}
	}
	n.Innloste = nil
	if harPal {
		if n.NyPalydende <= 0 || n.NyPalydende >= s.Palydende {
			return fmt.Errorf("ny pålydende må være mellom null og gjeldende pålydende (%s kr)", s.Palydende.Visning())
		}
		if err := s.sjekkKapital(s.AntallAksjer(), n.NyPalydende); err != nil {
			return err
		}
		s.Palydende = n.NyPalydende
		return nil
	}
	idx, err := s.velg(n.Aksjer)
	if err != nil {
		return err
	}
	if n.Formal == FormalSlettEgne {
		if err := s.krevEier(idx, SelskapetID); err != nil {
			return brudd("§ 12-1 første ledd nr. 2", "bare selskapets egne aksjer kan slettes: %v", err)
		}
	}
	var fjernes int64
	slett := map[int]bool{}
	type nokkel struct{ eier, klasse string }
	var rekkefolge []nokkel
	innlost := map[nokkel]Aksjenumre{}
	for _, i := range idx {
		p := s.poster[i]
		fjernes += p.Antall()
		slett[i] = true
		if len(p.Pant) > 0 {
			s.funn(Advarsel, "§ 4-8", "aksjene %d-%d som innløses, er pantsatt (%s); panthaver må varsles", p.Fra, p.Til, strings.Join(p.Pant, ", "))
		}
		k := nokkel{p.Eier, p.Klasse}
		if _, finnes := innlost[k]; !finnes {
			rekkefolge = append(rekkefolge, k)
		}
		innlost[k] = append(innlost[k], Intervall{p.Fra, p.Til})
	}
	if err := s.sjekkKapital(s.AntallAksjer()-fjernes, s.Palydende); err != nil {
		return err
	}
	for _, k := range rekkefolge {
		a, _ := innlost[k].normaliser()
		n.Innloste = append(n.Innloste, Tildeling{Aksjeeier: k.eier, Klasse: k.klasse, Antall: a.Antall(), Aksjer: a})
	}
	ut := s.poster[:0]
	for i, p := range s.poster {
		if !slett[i] {
			ut = append(ut, p)
		}
	}
	s.poster = ut
	s.fjernTommePant()
	s.nullstillEgneUnntak()
	return nil
}

func (s *Tilstand) fjernTommePant() {
	brukt := map[string]bool{}
	for _, p := range s.poster {
		for _, id := range p.Pant {
			brukt[id] = true
		}
	}
	for id := range s.Pant {
		if !brukt[id] {
			delete(s.Pant, id)
		}
	}
}

// --- Pant -------------------------------------------------------------------

func (s *Tilstand) pant(t *Transaksjon) error {
	p := t.Pant
	if !s.Vedtekter.TillaterPant() {
		return brudd("§ 4-8 første ledd", "vedtektene tillater ikke pantsettelse av aksjer")
	}
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("pantet må ha en ID")
	}
	if s.pantIDer[p.ID] {
		return fmt.Errorf("pant-ID %q er brukt før", p.ID)
	}
	if strings.TrimSpace(p.Panthaver.Navn) == "" {
		return brudd("§ 4-8 tredje ledd", "panthaverens navn skal innføres")
	}
	if p.Panthaver.Adresse == "" {
		s.funn(Advarsel, "§ 4-8 tredje ledd", "panthaverens adresse skal innføres")
	}
	if p.Panthaver.Orgnr != "" && !GyldigOrgnr(p.Panthaver.Orgnr) {
		s.funn(Advarsel, "§ 4-8 tredje ledd", "panthaverens organisasjonsnummer %s har ugyldig kontrollsiffer", p.Panthaver.Orgnr)
	}
	if err := s.krevAksjeeier(p.Eier, true); err != nil {
		return err
	}
	if !p.Meldt.IsZero() && p.Meldt.Etter(t.Dato) {
		return errors.New("pantet kan ikke innføres før selskapet har fått melding")
	}
	idx, err := s.velg(p.Aksjer)
	if err != nil {
		return err
	}
	if err := s.krevEier(idx, p.Eier); err != nil {
		return err
	}
	for _, i := range idx {
		pant := append(slices.Clone(s.poster[i].Pant), p.ID)
		sort.Strings(pant)
		s.poster[i].Pant = pant
	}
	if p.Panthaver.Orgnr != "" && p.Panthaver.Orgnr == s.bok.Selskap.Orgnr {
		s.funn(Advarsel, "§ 9-5", "selskapets avtalepant i egne aksjer regnes som erverv av egne aksjer og krever fullmakt etter § 9-4")
	}
	s.pantIDer[p.ID] = true
	s.Pant[p.ID] = &AktivtPant{Pantsettelse: *p, Innfort: t.Dato, Nr: t.Nr}
	return nil
}

func (s *Tilstand) pantSlettet(t *Transaksjon) error {
	id := t.PantSlettet.ID
	if _, ok := s.Pant[id]; !ok {
		return fmt.Errorf("det finnes ikke noe aktivt pant med ID %q", id)
	}
	for i := range s.poster {
		s.poster[i].Pant = slices.DeleteFunc(slices.Clone(s.poster[i].Pant), func(x string) bool { return x == id })
		if len(s.poster[i].Pant) == 0 {
			s.poster[i].Pant = nil
		}
	}
	delete(s.Pant, id)
	return nil
}

// --- Fullmakt ---------------------------------------------------------------

func (s *Tilstand) fullmakt(t *Transaksjon) error {
	f := t.Fullmakt
	if strings.TrimSpace(f.ID) == "" {
		return errors.New("fullmakten må ha en ID")
	}
	if _, finnes := s.Fullmakter[f.ID]; finnes {
		return fmt.Errorf("fullmakt-ID %q er brukt før", f.ID)
	}
	if err := krevBeslutning(f.Beslutningsdato, t.Dato); err != nil {
		return err
	}
	if f.Utloper.IsZero() {
		return errors.New("fullmakten må ha utløpsdato")
	}
	if f.Utloper.Foer(t.Dato) {
		return errors.New("fullmakten er utløpt før den er registrert")
	}
	if f.MaksPalydende <= 0 {
		return errors.New("fullmakten må angi høyeste samlede pålydende")
	}
	switch f.Type {
	case FullmaktKapitalforhoyelse:
		if f.Utloper.Etter(f.Beslutningsdato.PlussMaaneder(24)) {
			return brudd("§ 10-14 tredje ledd", "fullmakten kan ikke gis for mer enn to år")
		}
		if f.MaksPalydende.mustGange(2) > s.Aksjekapital() {
			return brudd("§ 10-14 tredje ledd", "fullmakten kan høyst gjelde halvparten av aksjekapitalen (%s kr) da fullmakten ble registrert", Belop(int64(s.Aksjekapital())/2).Visning())
		}
	case FullmaktEgneAksjer:
		if f.Utloper.Etter(f.Beslutningsdato.PlussMaaneder(24)) {
			return brudd("§ 9-4 annet ledd", "fullmakten kan ikke gjelde lenger enn to år")
		}
		if f.MinPris == 0 && f.MaksPris == 0 {
			s.funn(Advarsel, "§ 9-4 annet ledd", "fullmakten skal angi minste og høyeste beløp som kan betales for aksjene")
		}
		if f.MaksPris > 0 && f.MinPris > f.MaksPris {
			return errors.New("minstepris er høyere enn høyeste pris")
		}
	default:
		return fmt.Errorf("ukjent fullmaktstype %q (kapitalforhoyelse, egne_aksjer)", f.Type)
	}
	s.Fullmakter[f.ID] = &FullmaktStatus{Fullmakt: *f, Registrert: t.Dato}
	return nil
}

// --- Klassebytte og vedtekter ---------------------------------------------

func (s *Tilstand) klassebytte(t *Transaksjon) error {
	k := t.Klassebytte
	if !s.Vedtekter.Klassebytte {
		return brudd("§ 4-1 annet ledd", "vedtektene åpner ikke for bytte mellom aksjeklasser")
	}
	if err := s.sjekkKlasse(k.TilKlasse); err != nil {
		return err
	}
	idx, err := s.velg(k.Aksjer)
	if err != nil {
		return err
	}
	for _, i := range idx {
		s.poster[i].Klasse = k.TilKlasse
	}
	return nil
}

func (s *Tilstand) vedtektsendring(t *Transaksjon) error {
	v := t.Vedtektsendring
	if err := krevBeslutning(v.Beslutningsdato, t.Dato); err != nil {
		return err
	}
	if err := sjekkVedtekter(v.Vedtekter); err != nil {
		return err
	}
	nye := v.Vedtekter
	brukte := map[string]bool{}
	for _, p := range s.poster {
		brukte[p.Klasse] = true
	}
	if len(nye.Aksjeklasser) == 0 {
		if len(brukte) > 1 {
			return brudd("§ 4-1 første ledd", "aksjer i flere klasser finnes; de må slås sammen før klassene kan fjernes")
		}
		for i := range s.poster {
			s.poster[i].Klasse = ""
		}
	} else {
		for k := range brukte {
			if k == "" {
				if _, ok := nye.klasse(v.KlasseForEksisterende); !ok {
					return brudd("§ 4-1 første ledd", "eksisterende aksjer har ingen klasse; oppgi hvilken av de nye klassene de skal tilhøre (klasse_for_eksisterende_aksjer)")
				}
				continue
			}
			if _, ok := nye.klasse(k); !ok {
				return brudd("§ 4-1 første ledd", "aksjer i klasse %q finnes fortsatt, men klassen er fjernet fra vedtektene", k)
			}
		}
	}
	if nye.Verdipapirsentral != s.Vedtekter.Verdipapirsentral {
		s.funn(Advarsel, "§ 4-11", "overgang til eller fra verdipapirsentral krever varsel til aksjeeierne og kunngjøring senest to måneder før registreringen")
	}
	if !nye.TillaterPant() && len(s.Pant) > 0 {
		s.funn(Advarsel, "§ 4-8 første ledd", "vedtektene forbyr nå pant, men det finnes innførte pant")
	}
	if len(nye.Aksjeklasser) > 0 && brukte[""] {
		for i := range s.poster {
			s.poster[i].Klasse = v.KlasseForEksisterende
		}
	}
	s.Vedtekter = nye
	return nil
}

func (s *Tilstand) renummerering() error {
	var nr int64 = 1
	for i := range s.poster {
		n := s.poster[i].Antall()
		s.poster[i].Fra = nr
		s.poster[i].Til = nr + n - 1
		nr += n
	}
	s.hoyesteNr = nr - 1
	return nil
}

func (s *Tilstand) anmerkning(t *Transaksjon) error {
	a := t.Anmerkning
	if strings.TrimSpace(a.Tekst) == "" {
		return errors.New("anmerkningen mangler tekst")
	}
	if len(a.Aksjer) > 0 {
		if _, err := s.velg(a.Aksjer); err != nil {
			return err
		}
	}
	s.Anmerkninger = append(s.Anmerkninger, InnfortAnmerkning{Anmerkning: *a, Dato: t.Dato, Nr: t.Nr})
	return nil
}
