package calendar

import (
	"slices"
	"time"
)

// Each language lists its own words; English names everything, so anyone
// can search for "Oktoberfest" or "Fallas". `local` keeps regional
// occasions out of other languages' titles.
var occasions = slices.Concat(fixed, seasons, months())

var fixed = []occasion{
	{rank: 0, spans: day(time.December, 24), names: map[string][]string{
		"en": {"Christmas Eve"}, "es": {"Nochebuena"}, "ca": {"Nit de Nadal"}, "it": {"Vigilia di Natale"},
		"fr": {"Réveillon de Noël", "Veille de Noël"}, "de": {"Heiligabend", "Weihnachtsabend"}, "pt": {"Véspera de Natal", "Consoada"}}},
	{rank: 2, spans: days(time.December, 20, time.January, 6), names: map[string][]string{
		"en": {"Christmas", "Xmas", "Christmas holidays"}, "es": {"Navidad", "Navidades", "Vacaciones de Navidad"},
		"ca": {"Nadal", "Vacances de Nadal"}, "it": {"Natale", "Vacanze di Natale"}, "fr": {"Noël", "Vacances de Noël"},
		"de": {"Weihnachten", "Weihnachtsferien"}, "pt": {"Natal", "Férias de Natal"}}},
	{rank: 1, spans: days(time.December, 25, time.December, 26), names: map[string][]string{
		"en": {"Christmas Day", "Boxing Day"}, "es": {"Día de Navidad"}, "ca": {"Dia de Nadal", "Sant Esteve"},
		"it": {"Giorno di Natale", "Santo Stefano"}, "fr": {"Jour de Noël"}, "de": {"Erster Weihnachtstag", "Zweiter Weihnachtstag"},
		"pt": {"Dia de Natal"}}},
	{rank: 0, spans: day(time.December, 31), names: map[string][]string{
		"en": {"New Year's Eve"}, "es": {"Nochevieja", "Fin de Año"}, "ca": {"Nit de Cap d'Any"}, "it": {"San Silvestro"},
		"fr": {"Saint-Sylvestre", "Réveillon du Nouvel An"}, "de": {"Silvester"}, "pt": {"Réveillon", "Passagem de Ano", "Véspera de Ano Novo"}}},
	{rank: 0, spans: day(time.January, 1), names: map[string][]string{
		"en": {"New Year's Day", "New Year"}, "es": {"Año Nuevo"}, "ca": {"Cap d'Any", "Any Nou"}, "it": {"Capodanno"},
		"fr": {"Nouvel An", "Jour de l'An"}, "de": {"Neujahr"}, "pt": {"Ano Novo"}}},
	{rank: 0, spans: days(time.January, 5, time.January, 6), local: []string{"es", "ca", "it", "fr", "de", "pt"}, names: map[string][]string{
		"en": {"Epiphany", "Three Kings' Day"}, "es": {"Reyes", "Día de Reyes", "Reyes Magos"}, "ca": {"Reis", "Dia de Reis"},
		"it": {"Epifania", "Befana"}, "fr": {"Épiphanie", "Fête des Rois"}, "de": {"Heilige Drei Könige", "Dreikönigstag"},
		"pt": {"Dia de Reis"}}},

	{rank: 0, spans: day(time.February, 14), names: map[string][]string{
		"en": {"Valentine's Day"}, "es": {"San Valentín"}, "ca": {"Sant Valentí"}, "it": {"San Valentino"},
		"fr": {"Saint-Valentin"}, "de": {"Valentinstag"}, "pt": {"Dia dos Namorados", "São Valentim"}}},
	{rank: 1, spans: easter(-52, -46), names: map[string][]string{
		"en": {"Carnival", "Mardi Gras"}, "es": {"Carnaval", "Carnavales"}, "ca": {"Carnestoltes", "Carnaval"},
		"it": {"Carnevale"}, "fr": {"Carnaval", "Mardi gras"}, "de": {"Karneval", "Fasching", "Fastnacht"}, "pt": {"Carnaval", "Entrudo"}}},
	{rank: 1, spans: days(time.March, 15, time.March, 19), local: []string{"es", "ca"}, names: map[string][]string{
		"en": {"Fallas"}, "es": {"Fallas"}, "ca": {"Falles"}}},
	{rank: 2, spans: easter(-7, 1), names: map[string][]string{
		"en": {"Holy Week"}, "es": {"Semana Santa"}, "ca": {"Setmana Santa"}, "it": {"Settimana Santa"},
		"fr": {"Semaine sainte"}, "de": {"Karwoche"}, "pt": {"Semana Santa"}}},
	{rank: 1, spans: easter(-2, 1), local: []string{"en", "it", "fr", "de"}, names: map[string][]string{
		"en": {"Easter"}, "es": {"Pascua", "Domingo de Resurrección"}, "ca": {"Pasqua", "Dilluns de Pasqua"}, "it": {"Pasqua", "Pasquetta"},
		"fr": {"Pâques"}, "de": {"Ostern"}, "pt": {"Páscoa"}}},
	{rank: 0, spans: day(time.April, 23), local: []string{"ca"}, names: map[string][]string{
		"en": {"St George's Day"}, "es": {"Sant Jordi", "Día del Libro"}, "ca": {"Sant Jordi", "Diada de Sant Jordi"}}},
	{rank: 1, spans: easter(49, 50), local: []string{"ca", "fr", "de"}, names: map[string][]string{
		"en": {"Pentecost", "Whitsun"}, "es": {"Pentecostés"}, "ca": {"Pasqua Granada", "Pentecosta"}, "it": {"Pentecoste"},
		"fr": {"Pentecôte"}, "de": {"Pfingsten"}, "pt": {"Pentecostes"}}},

	{rank: 0, spans: days(time.June, 23, time.June, 24), local: []string{"es", "ca", "pt"}, names: map[string][]string{
		"en": {"Midsummer", "St John's Eve"}, "es": {"San Juan", "Noche de San Juan"}, "ca": {"Sant Joan", "Revetlla de Sant Joan"},
		"it": {"San Giovanni"}, "fr": {"Saint-Jean", "Fête de la Saint-Jean"}, "de": {"Johannistag", "Johannisnacht"},
		"pt": {"São João", "Noite de São João"}}},
	{rank: 2, spans: month(time.June), local: []string{"pt"}, names: map[string][]string{
		"en": {"Festa Junina"}, "pt": {"Festa Junina", "Festas Juninas"}}},
	{rank: 0, spans: day(time.July, 14), local: []string{"fr"}, names: map[string][]string{
		"en": {"Bastille Day"}, "fr": {"14 juillet", "Fête nationale"}}},
	{rank: 0, spans: day(time.August, 15), local: []string{"it"}, names: map[string][]string{
		"en": {"Assumption"}, "es": {"Asunción"}, "ca": {"Mare de Déu d'Agost", "l'Assumpció"}, "it": {"Ferragosto"},
		"fr": {"Assomption"}, "de": {"Mariä Himmelfahrt"}, "pt": {"Assunção"}}},

	{rank: 0, spans: day(time.September, 11), local: []string{"ca"}, names: map[string][]string{
		"en": {"Diada"}, "ca": {"Diada", "Diada Nacional de Catalunya"}}},
	{rank: 2, spans: oktoberfest, local: []string{"de"}, names: map[string][]string{
		"en": {"Oktoberfest"}, "de": {"Oktoberfest", "Wiesn"}}},
	{rank: 0, spans: day(time.October, 31), names: map[string][]string{
		"en": {"Halloween"}, "es": {"Halloween", "Noche de Brujas"}, "ca": {"Castanyada", "Halloween"}, "it": {"Halloween"},
		"fr": {"Halloween"}, "de": {"Halloween"}, "pt": {"Halloween", "Dia das Bruxas"}}},
	{rank: 0, spans: day(time.November, 1), local: []string{"es", "ca", "it", "fr", "de", "pt"}, names: map[string][]string{
		"en": {"All Saints' Day"}, "es": {"Todos los Santos"}, "ca": {"Tots Sants"}, "it": {"Ognissanti", "Tutti i Santi"},
		"fr": {"Toussaint"}, "de": {"Allerheiligen"}, "pt": {"Dia de Todos os Santos"}}},
	{rank: 0, spans: day(time.November, 11), local: []string{"de"}, names: map[string][]string{
		"en": {"St Martin's Day"}, "it": {"San Martino"}, "fr": {"Saint-Martin"}, "de": {"Sankt Martin", "Martinstag", "Laternenumzug"}}},
	{rank: 0, spans: nthWeekday(4, time.Thursday, time.November), local: []string{"en"}, names: map[string][]string{
		"en": {"Thanksgiving"}}},
	{rank: 0, spans: day(time.December, 6), local: []string{"de", "fr"}, names: map[string][]string{
		"en": {"St Nicholas Day"}, "it": {"San Nicola"}, "fr": {"Saint-Nicolas"}, "de": {"Nikolaus", "Nikolaustag"}}},
}

// Seasons, like months, are only for search; summer is when families film
// most, so the home page may name it.
var seasons = []occasion{
	{rank: 3, spans: season([2]int{3, 20}, [2]int{6, 20}), names: map[string][]string{
		"en": {"spring"}, "es": {"primavera"}, "ca": {"primavera"}, "it": {"primavera"}, "fr": {"printemps"}, "de": {"Frühling"}, "pt": {"primavera"}}},
	summer,
	{rank: 3, spans: season([2]int{9, 23}, [2]int{12, 20}), names: map[string][]string{
		"en": {"autumn", "fall"}, "es": {"otoño"}, "ca": {"tardor"}, "it": {"autunno"}, "fr": {"automne"}, "de": {"Herbst"}, "pt": {"outono"}}},
	{rank: 3, spans: season([2]int{12, 21}, [2]int{3, 19}), names: map[string][]string{
		"en": {"winter"}, "es": {"invierno"}, "ca": {"hivern"}, "it": {"inverno"}, "fr": {"hiver"}, "de": {"Winter"}, "pt": {"inverno"}}},
}

var summer = occasion{rank: 3, spans: season([2]int{6, 21}, [2]int{9, 22}), names: map[string][]string{
	"en": {"summer"}, "es": {"verano"}, "ca": {"estiu"}, "it": {"estate"}, "fr": {"été"}, "de": {"Sommer"}, "pt": {"verão"}}}

// The first name is used in dates.
var monthNames = map[string][12][]string{
	"en": {{"January"}, {"February"}, {"March"}, {"April"}, {"May"}, {"June"}, {"July"}, {"August"}, {"September"}, {"October"}, {"November"}, {"December"}},
	"es": {{"enero"}, {"febrero"}, {"marzo"}, {"abril"}, {"mayo"}, {"junio"}, {"julio"}, {"agosto"}, {"septiembre", "setiembre"}, {"octubre"}, {"noviembre"}, {"diciembre"}},
	"ca": {{"gener"}, {"febrer"}, {"març"}, {"abril"}, {"maig"}, {"juny"}, {"juliol"}, {"agost"}, {"setembre"}, {"octubre"}, {"novembre"}, {"desembre"}},
	"it": {{"gennaio"}, {"febbraio"}, {"marzo"}, {"aprile"}, {"maggio"}, {"giugno"}, {"luglio"}, {"agosto"}, {"settembre"}, {"ottobre"}, {"novembre"}, {"dicembre"}},
	"fr": {{"janvier"}, {"février"}, {"mars"}, {"avril"}, {"mai"}, {"juin"}, {"juillet"}, {"août"}, {"septembre"}, {"octobre"}, {"novembre"}, {"décembre"}},
	"de": {{"Januar", "Jänner"}, {"Februar"}, {"März"}, {"April"}, {"Mai"}, {"Juni"}, {"Juli"}, {"August"}, {"September"}, {"Oktober"}, {"November"}, {"Dezember"}},
	"pt": {{"janeiro"}, {"fevereiro"}, {"março"}, {"abril"}, {"maio"}, {"junho"}, {"julho"}, {"agosto"}, {"setembro"}, {"outubro"}, {"novembro"}, {"dezembro"}},
}

// months are occasions too, for search ("agosto 2015").
func months() (out []occasion) {
	for m := time.January; m <= time.December; m++ {
		names := map[string][]string{}
		for lang, months := range monthNames {
			names[lang] = months[m-1]
		}
		out = append(out, occasion{rank: 3, spans: month(m), names: names})
	}
	return out
}
