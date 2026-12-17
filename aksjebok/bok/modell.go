package bok

// Formatversjon for JSON-filen.
const Format = "aksjebok/v1"

// SelskapetID er den reserverte aksjeeier-ID-en for selskapets egne aksjer
// (aksjeloven kapittel 9).
const SelskapetID = "selskapet"

// Aksjebok er hele aksjeeierboken: selskapet, registeret over aksjeeiere og
// den kronologiske transaksjonsloggen. Beholdningene på et gitt tidspunkt
// regnes alltid ut ved å spille av transaksjonene; de lagres ikke. Det gjør at
// historikken over tidligere aksjeeiere (§ 4-7 tredje ledd) aldri går tapt.
type Aksjebok struct {
	Format        string        `json:"format"`
	Selskap       Selskap       `json:"selskap"`
	Aksjeeiere    []Aksjeeier   `json:"aksjeeiere"`
	Transaksjoner []Transaksjon `json:"transaksjoner"`
}

// Selskap er aksjeselskapet boken gjelder.
type Selskap struct {
	Navn  string `json:"navn"`
	Orgnr string `json:"orgnr"`
}

// Aksjeeiertyper.
const (
	TypePerson  = "person"
	TypeSelskap = "selskap"
	TypeSameie  = "sameie"
)

// Aksjeeier inneholder opplysningene § 4-5 annet ledd krever.
type Aksjeeier struct {
	ID   string `json:"id"`
	Type string `json:"type"` // person | selskap | sameie
	Navn string `json:"navn"`
	// Fødselsdato for personer.
	Fodselsdato Dato `json:"fodselsdato,omitzero"`
	// Organisasjonsnummer eller lignende identifikasjonsnummer for juridiske personer.
	Orgnr string `json:"orgnr,omitempty"`
	// Digital adresse (e-post). Er ikke offentlig, jf. § 4-6.
	DigitalAdresse string `json:"digital_adresse,omitempty"`
	// Bostedsadresse for personer, forretningsadresse for juridiske personer.
	Adresse string `json:"adresse,omitempty"`
	// Eventuell postadresse for juridiske personer.
	Postadresse string `json:"postadresse,omitempty"`
	// For aksjer i sameie (§ 4-3): sameierne og hvem som opptrer overfor selskapet.
	Sameiere     []string `json:"sameiere,omitempty"`
	Representant string   `json:"representant,omitempty"`
}

// Vedtekter inneholder de vedtektsbestemmelsene som påvirker aksjeboken.
// Feltene som er pekere har lovens standardløsning når de mangler.
type Vedtekter struct {
	// § 4-15 annet ledd: samtykke kreves med mindre vedtektene sier noe annet.
	SamtykkeKreves *bool `json:"samtykke_kreves,omitempty"`
	// § 4-15 tredje ledd og § 4-19: aksjeeierne har forkjøpsrett med mindre
	// vedtektene sier noe annet.
	Forkjopsrett *bool `json:"forkjopsrett,omitempty"`
	// § 4-8 første ledd: aksjer kan pantsettes med mindre vedtektene sier noe annet.
	PantTillatt *bool `json:"pant_tillatt,omitempty"`
	// § 4-1: aksjeklasser. Tom liste betyr én aksjeklasse.
	Aksjeklasser []Aksjeklasse `json:"aksjeklasser,omitempty"`
	// § 4-1 annet ledd: aksjer kan byttes mellom klasser.
	Klassebytte bool `json:"klassebytte,omitempty"`
	// § 10-4 annet ledd annet punktum: fortrinnsrett bare innen egen klasse.
	FortrinnsrettInnenKlasse bool `json:"fortrinnsrett_innen_klasse,omitempty"`
	// § 4-4: aksjene er registrert i en verdipapirsentral (da føres ikke aksjeeierbok).
	Verdipapirsentral string `json:"verdipapirsentral,omitempty"`
}

// Aksjeklasse etter § 4-1.
type Aksjeklasse struct {
	Kode        string `json:"kode"`
	Beskrivelse string `json:"beskrivelse,omitempty"`
	// § 5-3 første ledd: aksjer i klassen gir ikke stemmerett.
	UtenStemmerett bool `json:"uten_stemmerett,omitempty"`
}

func sann(p *bool, standard bool) bool {
	if p == nil {
		return standard
	}
	return *p
}

// KreverSamtykke gir om erverv krever samtykke (§ 4-15 annet ledd).
func (v Vedtekter) KreverSamtykke() bool { return sann(v.SamtykkeKreves, true) }

// HarForkjopsrett gir om aksjeeierne har forkjøpsrett (§ 4-19).
func (v Vedtekter) HarForkjopsrett() bool { return sann(v.Forkjopsrett, true) }

// TillaterPant gir om aksjer kan pantsettes (§ 4-8).
func (v Vedtekter) TillaterPant() bool { return sann(v.PantTillatt, true) }

func (v Vedtekter) klasse(kode string) (Aksjeklasse, bool) {
	for _, k := range v.Aksjeklasser {
		if k.Kode == kode {
			return k, true
		}
	}
	return Aksjeklasse{}, false
}

// Bool er en hjelper for å lage *bool.
func Bool(b bool) *bool { return &b }

// ---------------------------------------------------------------------------
// Transaksjoner
// ---------------------------------------------------------------------------

// Type angir hva slags transaksjon det er.
type Type string

const (
	TStiftelse       Type = "stiftelse"
	TOverdragelse    Type = "overdragelse"
	TEmisjon         Type = "emisjon"
	TFondsemisjon    Type = "fondsemisjon"
	TSplitt          Type = "splitt"
	TSpleis          Type = "spleis"
	TNedsetting      Type = "nedsetting"
	TPant            Type = "pant"
	TPantSlettet     Type = "pant_slettet"
	TFullmakt        Type = "fullmakt"
	TKlassebytte     Type = "klassebytte"
	TVedtektsendring Type = "vedtektsendring"
	TRenummerering   Type = "renummerering"
	TAnmerkning      Type = "anmerkning"
)

// Transaksjon er én innføring i aksjeeierboken. Dato er dagen for innføringen
// (§ 4-7 første ledd) eller virkningstidspunktet for selskapshandlingen, f.eks.
// registreringen i Foretaksregisteret ved kapitalforhøyelse (§ 4-9, § 10-11).
//
// Nøyaktig ett av detaljfeltene skal være satt, og det skal svare til Type.
// Felter merket «utregnet» fylles inn av programmet ved avspilling.
type Transaksjon struct {
	Nr      int    `json:"nr"`
	Type    Type   `json:"type"`
	Dato    Dato   `json:"dato"`
	Merknad string `json:"merknad,omitempty"`

	Stiftelse       *Stiftelse       `json:"stiftelse,omitempty"`
	Overdragelse    *Overdragelse    `json:"overdragelse,omitempty"`
	Emisjon         *Emisjon         `json:"emisjon,omitempty"`
	Fondsemisjon    *Fondsemisjon    `json:"fondsemisjon,omitempty"`
	Splitt          *Splitt          `json:"splitt,omitempty"`
	Nedsetting      *Nedsetting      `json:"nedsetting,omitempty"`
	Pant            *Pantsettelse    `json:"pant,omitempty"`
	PantSlettet     *PantSletting    `json:"pant_slettet,omitempty"`
	Fullmakt        *Fullmakt        `json:"fullmakt,omitempty"`
	Klassebytte     *Klassebytte     `json:"klassebytte,omitempty"`
	Vedtektsendring *Vedtektsendring `json:"vedtektsendring,omitempty"`
	Renummerering   *Renummerering   `json:"renummerering,omitempty"`
	Anmerkning      *Anmerkning      `json:"anmerkning,omitempty"`
}

// Stiftelse er første transaksjon. Aksjene nummereres fra 1 i den rekkefølgen
// tegningene står.
type Stiftelse struct {
	Palydende Belop     `json:"palydende"`
	Vedtekter Vedtekter `json:"vedtekter"`
	Tegninger []Tegning `json:"tegninger"`
}

// Tegning av nye aksjer.
type Tegning struct {
	Aksjeeier string `json:"aksjeeier"`
	Antall    int64  `json:"antall"`
	Klasse    string `json:"klasse,omitempty"`
	// Tegningskurs per aksje. Standard er pålydende.
	Kurs Belop `json:"kurs,omitzero"`
	// Utregnet: aksjenumrene tegneren fikk.
	Aksjer Aksjenumre `json:"aksjer,omitzero"`
}

// Grunnlag for eierskifte.
const (
	GrunnlagSalg              = "salg"
	GrunnlagGave              = "gave"
	GrunnlagArv               = "arv"
	GrunnlagSkifte            = "skifte"
	GrunnlagTvangssalg        = "tvangssalg"
	GrunnlagTvangsinndrivelse = "tvangsinndrivelse"
	GrunnlagFusjon            = "fusjon"
	GrunnlagFisjon            = "fisjon"
	GrunnlagInnlosning        = "innlosning"
	GrunnlagAnnet             = "annet"
)

// Overdragelse er eierskifte for bestemte aksjer (§§ 4-7, 4-12 til 4-23).
type Overdragelse struct {
	Fra    string     `json:"fra"`
	Til    string     `json:"til"`
	Aksjer Aksjenumre `json:"aksjer"`
	// salg, gave, arv, skifte, tvangssalg, tvangsinndrivelse, fusjon, fisjon, innlosning, annet
	Grunnlag string `json:"grunnlag"`
	// Dato for avtalen/ervervet. Standard er innføringsdatoen.
	Avtaledato Dato `json:"avtaledato,omitzero"`
	// Dato selskapet fikk melding om ervervet (§ 4-12). Standard er avtaledatoen.
	Meldt            Dato  `json:"meldt,omitzero"`
	VederlagPerAksje Belop `json:"vederlag_per_aksje,omitzero"`
	// Påkrevd når vedtektene ikke har fritatt fra samtykke (§ 4-15 annet ledd).
	Samtykke *Samtykke `json:"samtykke,omitempty"`
	// Påkrevd når aksjeeierne har forkjøpsrett (§ 4-19).
	Forkjopsrett *Forkjopsrett `json:"forkjopsrett,omitempty"`
	// Styrefullmakt (§ 9-4) når selskapet erverver egne aksjer.
	Fullmakt string `json:"fullmakt,omitempty"`
}

// Samtykkestatus etter § 4-16.
const (
	SamtykkeGitt       = "gitt"
	SamtykkeAnsettGitt = "ansett_gitt" // § 4-16 fjerde ledd: ikke nektet innen to måneder
	SamtykkeNektet     = "nektet"
)

// Samtykke fra selskapet til ervervet.
type Samtykke struct {
	Status  string `json:"status"`
	Dato    Dato   `json:"dato,omitzero"`
	Merknad string `json:"merknad,omitempty"`
}

// Forkjøpsrettstatus etter §§ 4-19 til 4-23.
const (
	ForkjopFrafalt = "frafalt" // alle rettighetshavere har gitt avkall
	ForkjopUtlopt  = "utlopt"  // fristen på to måneder (§ 4-23) er ute uten at retten er brukt
	ForkjopUnntatt = "unntatt" // erververen er personlig nærstående eller slektning i rett linje (§ 4-21 annet ledd)
	ForkjopUtovd   = "utovd"   // overdragelsen er selve utøvelsen av forkjøpsretten
)

// Forkjopsrett dokumenterer hvordan forkjøpsretten er avklart.
type Forkjopsrett struct {
	Status  string `json:"status"`
	Merknad string `json:"merknad,omitempty"`
}

// Innskuddsformer ved emisjon.
const (
	InnskuddPenger   = "penger"
	InnskuddTing     = "tingsinnskudd"
	InnskuddMotregne = "motregning"
)

// Emisjon er kapitalforhøyelse ved nytegning (kapittel 10 I og II).
// Dato er registreringen i Foretaksregisteret (§ 10-11). Nye aksjer får
// numre etter det høyeste nummeret som er brukt.
type Emisjon struct {
	// Generalforsamlingens beslutning, eller styrets beslutning ved fullmakt.
	Beslutningsdato Dato `json:"beslutningsdato"`
	// ID til styrefullmakt etter § 10-14 når styret beslutter.
	Fullmakt                string `json:"fullmakt,omitempty"`
	Tegningsfrist           Dato   `json:"tegningsfrist,omitzero"`
	MeldtForetaksregisteret Dato   `json:"meldt_foretaksregisteret,omitzero"`
	// Kontroll mot gjeldende pålydende (§ 3-1 annet ledd). Kan utelates.
	Palydende Belop `json:"palydende,omitzero"`
	// Tegningskurs per aksje (§ 2-12 første ledd: ikke lavere enn pålydende).
	Kurs Belop `json:"kurs"`
	// penger (standard), tingsinnskudd eller motregning.
	Innskudd string `json:"innskudd,omitempty"`
	// § 10-5: generalforsamlingen har vedtatt å fravike fortrinnsretten.
	FortrinnsrettFraveket bool      `json:"fortrinnsrett_fraveket,omitempty"`
	Klasse                string    `json:"klasse,omitempty"`
	Tegninger             []Tegning `json:"tegninger"`
}

// Forhold som "1:4" (én ny aksje per fire eksisterende).
type Forhold struct {
	Nye int64 `json:"nye"`
	Per int64 `json:"per"`
}

// Fondsemisjon etter §§ 10-20 til 10-23.
type Fondsemisjon struct {
	Beslutningsdato Dato `json:"beslutningsdato"`
	// Enten forhøyes pålydende …
	NyPalydende Belop `json:"ny_palydende,omitzero"`
	// … eller det utstedes nye aksjer i forhold til eksisterende (§ 10-23).
	NyeAksjer *Forhold `json:"nye_aksjer,omitempty"`
	// Utregnet: hvem som fikk hvilke nye aksjer.
	Tildelinger []Tildeling `json:"tildelinger,omitempty"`
}

// Tildeling av aksjer til en eksisterende aksjeeier.
type Tildeling struct {
	Aksjeeier string     `json:"aksjeeier"`
	Klasse    string     `json:"klasse,omitempty"`
	Antall    int64      `json:"antall"`
	Aksjer    Aksjenumre `json:"aksjer,omitzero"`
}

// Splitt brukes både for splitt og spleis (endring av pålydende ved
// vedtektsendring, § 2-2 første ledd nr. 4 og § 5-18).
type Splitt struct {
	Beslutningsdato Dato `json:"beslutningsdato"`
	// Splitt: hver aksje blir Faktor aksjer. Spleis: Faktor aksjer blir én.
	Faktor int64 `json:"faktor"`
}

// Formål med kapitalnedsetting (§ 12-1 første ledd).
const (
	FormalDekningTap  = "dekning_tap"
	FormalUtdeling    = "utdeling"
	FormalSlettEgne   = "sletting_egne_aksjer"
	FormalAvsetteFond = "fond"
)

// Nedsetting av aksjekapitalen (kapittel 12). Dato er ikrafttredelsen.
type Nedsetting struct {
	Beslutningsdato Dato   `json:"beslutningsdato"`
	Formal          string `json:"formal"`
	// Enten nedsettes pålydende …
	NyPalydende Belop `json:"ny_palydende,omitzero"`
	// … eller aksjer innløses/slettes.
	Aksjer           Aksjenumre `json:"aksjer,omitzero"`
	UtdelingPerAksje Belop      `json:"utdeling_per_aksje,omitzero"`
	// § 12-7 annet ledd: vedtektsbestemt innløsning uten kreditorvarsel.
	UtenKreditorvarsel bool `json:"uten_kreditorvarsel,omitempty"`
	// Utregnet: hvem som fikk aksjer innløst.
	Innloste []Tildeling `json:"innloste,omitempty"`
}

// Pantsettelse av aksjer (§ 4-8). Dato er innføringsdagen.
type Pantsettelse struct {
	ID        string     `json:"id"`
	Eier      string     `json:"eier"`
	Aksjer    Aksjenumre `json:"aksjer"`
	Panthaver Panthaver  `json:"panthaver"`
	Meldt     Dato       `json:"meldt,omitzero"`
}

// Panthaver etter § 4-8 tredje ledd.
type Panthaver struct {
	Navn string `json:"navn"`
	// Organisasjonsnummer for juridiske personer.
	Orgnr   string `json:"orgnr,omitempty"`
	Adresse string `json:"adresse,omitempty"`
}

// PantSletting fjerner en pantsettelse.
type PantSletting struct {
	ID string `json:"id"`
}

// Fullmaktstyper.
const (
	FullmaktKapitalforhoyelse = "kapitalforhoyelse" // § 10-14
	FullmaktEgneAksjer        = "egne_aksjer"       // § 9-4
)

// Fullmakt fra generalforsamlingen til styret. Dato er registreringen i
// Foretaksregisteret, som må skje før fullmakten kan brukes.
type Fullmakt struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Beslutningsdato Dato   `json:"beslutningsdato"`
	Utloper         Dato   `json:"utloper"`
	// Høyeste samlede pålydende som kan utstedes/erverves.
	MaksPalydende Belop `json:"maks_palydende"`
	// § 9-4 annet ledd: minste og høyeste pris per aksje.
	MinPris  Belop `json:"min_pris,omitzero"`
	MaksPris Belop `json:"maks_pris,omitzero"`
	// § 10-14 annet ledd nr. 3 og 4.
	FortrinnsrettKanFravikes bool `json:"fortrinnsrett_kan_fravikes,omitempty"`
	Tingsinnskudd            bool `json:"tingsinnskudd,omitempty"`
}

// Klassebytte etter § 4-1 annet ledd.
type Klassebytte struct {
	Aksjer    Aksjenumre `json:"aksjer"`
	TilKlasse string     `json:"til_klasse"`
}

// Vedtektsendring som påvirker aksjeboken (§ 5-18).
type Vedtektsendring struct {
	Beslutningsdato Dato      `json:"beslutningsdato"`
	Vedtekter       Vedtekter `json:"vedtekter"`
	// Når aksjeklasser innføres: klassen de eksisterende aksjene skal tilhøre.
	KlasseForEksisterende string `json:"klasse_for_eksisterende_aksjer,omitempty"`
}

// Renummerering gir aksjene fortløpende numre fra 1 i dagens rekkefølge.
type Renummerering struct{}

// Anmerkning etter § 4-7 annet ledd, når selskapet på annen måte blir kjent
// med at en aksje er overdratt, eller annen merknad.
type Anmerkning struct {
	Tekst    string     `json:"tekst"`
	Aksjer   Aksjenumre `json:"aksjer,omitzero"`
	Erverver string     `json:"erverver,omitempty"`
}
