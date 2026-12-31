package civiltime

import (
	"slices"
	"strings"
)

// The names of names.json in contracts/time-v1: spellings only, no clock
// rules. A test holds this file to that one.

var areas = map[string]string{
	"Africa": "Abidjan Accra Addis_Ababa Algiers Asmara Bamako Bangui Banjul Bissau Blantyre " +
		"Brazzaville Bujumbura Cairo Casablanca Ceuta Conakry Dakar Dar_es_Salaam " +
		"Djibouti Douala El_Aaiun Freetown Gaborone Harare Johannesburg Juba Kampala " +
		"Khartoum Kigali Kinshasa Lagos Libreville Lome Luanda Lubumbashi Lusaka Malabo " +
		"Maputo Maseru Mbabane Mogadishu Monrovia Nairobi Ndjamena Niamey Nouakchott " +
		"Ouagadougou Porto-Novo Sao_Tome Tripoli Tunis Windhoek",
	"America": "Adak Anchorage Anguilla Antigua Araguaina Argentina/Buenos_Aires " +
		"Argentina/Catamarca Argentina/Cordoba Argentina/Jujuy Argentina/La_Rioja " +
		"Argentina/Mendoza Argentina/Rio_Gallegos Argentina/Salta Argentina/San_Juan " +
		"Argentina/San_Luis Argentina/Tucuman Argentina/Ushuaia Aruba Asuncion Atikokan " +
		"Bahia Bahia_Banderas Barbados Belem Belize Blanc-Sablon Boa_Vista Bogota Boise " +
		"Cambridge_Bay Campo_Grande Cancun Caracas Cayenne Cayman Chicago Chihuahua " +
		"Ciudad_Juarez Costa_Rica Coyhaique Creston Cuiaba Curacao Danmarkshavn Dawson " +
		"Dawson_Creek Denver Detroit Dominica Edmonton Eirunepe El_Salvador Fort_Nelson " +
		"Fortaleza Glace_Bay Goose_Bay Grand_Turk Grenada Guadeloupe Guatemala Guayaquil " +
		"Guyana Halifax Havana Hermosillo Indiana/Indianapolis Indiana/Knox " +
		"Indiana/Marengo Indiana/Petersburg Indiana/Tell_City Indiana/Vevay " +
		"Indiana/Vincennes Indiana/Winamac Inuvik Iqaluit Jamaica Juneau " +
		"Kentucky/Louisville Kentucky/Monticello Kralendijk La_Paz Lima Los_Angeles " +
		"Lower_Princes Maceio Managua Manaus Marigot Martinique Matamoros Mazatlan " +
		"Menominee Merida Metlakatla Mexico_City Miquelon Moncton Monterrey Montevideo " +
		"Montserrat Nassau New_York Nome Noronha North_Dakota/Beulah North_Dakota/Center " +
		"North_Dakota/New_Salem Nuuk Ojinaga Panama Paramaribo Phoenix Port-au-Prince " +
		"Port_of_Spain Porto_Velho Puerto_Rico Punta_Arenas Rankin_Inlet Recife Regina " +
		"Resolute Rio_Branco Santarem Santiago Santo_Domingo Sao_Paulo Scoresbysund Sitka " +
		"St_Barthelemy St_Johns St_Kitts St_Lucia St_Thomas St_Vincent Swift_Current " +
		"Tegucigalpa Thule Tijuana Toronto Tortola Vancouver Whitehorse Winnipeg Yakutat",
	"Antarctica": "Casey Davis DumontDUrville Macquarie Mawson McMurdo Palmer Rothera Syowa Troll " +
		"Vostok",
	"Arctic": "Longyearbyen",
	"Asia": "Aden Almaty Amman Anadyr Aqtau Aqtobe Ashgabat Atyrau Baghdad Bahrain Baku " +
		"Bangkok Barnaul Beirut Bishkek Brunei Chita Colombo Damascus Dhaka Dili Dubai " +
		"Dushanbe Famagusta Gaza Hebron Ho_Chi_Minh Hong_Kong Hovd Irkutsk Jakarta " +
		"Jayapura Jerusalem Kabul Kamchatka Karachi Kathmandu Khandyga Kolkata " +
		"Krasnoyarsk Kuala_Lumpur Kuching Kuwait Macau Magadan Makassar Manila Muscat " +
		"Nicosia Novokuznetsk Novosibirsk Omsk Oral Phnom_Penh Pontianak Pyongyang Qatar " +
		"Qostanay Qyzylorda Riyadh Sakhalin Samarkand Seoul Shanghai Singapore " +
		"Srednekolymsk Taipei Tashkent Tbilisi Tehran Thimphu Tokyo Tomsk Ulaanbaatar " +
		"Urumqi Ust-Nera Vientiane Vladivostok Yakutsk Yangon Yekaterinburg Yerevan",
	"Atlantic": "Azores Bermuda Canary Cape_Verde Faroe Madeira Reykjavik South_Georgia St_Helena " +
		"Stanley",
	"Australia": "Adelaide Brisbane Broken_Hill Darwin Eucla Hobart Lindeman Lord_Howe Melbourne " +
		"Perth Sydney",
	"Europe": "Amsterdam Andorra Astrakhan Athens Belgrade Berlin Bratislava Brussels Bucharest " +
		"Budapest Busingen Chisinau Copenhagen Dublin Gibraltar Guernsey Helsinki " +
		"Isle_of_Man Istanbul Jersey Kaliningrad Kirov Kyiv Lisbon Ljubljana London " +
		"Luxembourg Madrid Malta Mariehamn Minsk Monaco Moscow Oslo Paris Podgorica " +
		"Prague Riga Rome Samara San_Marino Sarajevo Saratov Simferopol Skopje Sofia " +
		"Stockholm Tallinn Tirane Ulyanovsk Vaduz Vatican Vienna Vilnius Volgograd Warsaw " +
		"Zagreb Zurich",
	"Indian": "Antananarivo Chagos Christmas Cocos Comoro Kerguelen Mahe Maldives Mauritius " +
		"Mayotte Reunion",
	"Pacific": "Apia Auckland Bougainville Chatham Chuuk Easter Efate Fakaofo Fiji Funafuti " +
		"Galapagos Gambier Guadalcanal Guam Honolulu Kanton Kiritimati Kosrae Kwajalein " +
		"Majuro Marquesas Midway Nauru Niue Norfolk Noumea Pago_Pago Palau Pitcairn " +
		"Pohnpei Port_Moresby Rarotonga Saipan Tahiti Tarawa Tongatapu Wake Wallis",
}

// zoneNames returns every listed Area/Location name, sorted.
func zoneNames() []string {
	var names []string
	for area, rest := range areas {
		for _, place := range strings.Fields(rest) {
			names = append(names, area+"/"+place)
		}
	}
	slices.Sort(names)
	return names
}

// renamed maps an obsolete spelling to the present-day one.
//
//nolint:misspell // zone names, spelled as the database spells them
var renamed = map[string]string{
	"Africa/Asmera":                    "Africa/Asmara",
	"Africa/Timbuktu":                  "Africa/Bamako",
	"America/Argentina/ComodRivadavia": "America/Argentina/Catamarca",
	"America/Atka":                     "America/Adak",
	"America/Buenos_Aires":             "America/Argentina/Buenos_Aires",
	"America/Catamarca":                "America/Argentina/Catamarca",
	"America/Coral_Harbour":            "America/Atikokan",
	"America/Cordoba":                  "America/Argentina/Cordoba",
	"America/Ensenada":                 "America/Tijuana",
	"America/Fort_Wayne":               "America/Indiana/Indianapolis",
	"America/Godthab":                  "America/Nuuk",
	"America/Indianapolis":             "America/Indiana/Indianapolis",
	"America/Jujuy":                    "America/Argentina/Jujuy",
	"America/Knox_IN":                  "America/Indiana/Knox",
	"America/Louisville":               "America/Kentucky/Louisville",
	"America/Mendoza":                  "America/Argentina/Mendoza",
	"America/Montreal":                 "America/Toronto",
	"America/Nipigon":                  "America/Toronto",
	"America/Pangnirtung":              "America/Iqaluit",
	"America/Porto_Acre":               "America/Rio_Branco",
	"America/Rainy_River":              "America/Winnipeg",
	"America/Rosario":                  "America/Argentina/Cordoba",
	"America/Santa_Isabel":             "America/Tijuana",
	"America/Shiprock":                 "America/Denver",
	"America/Thunder_Bay":              "America/Toronto",
	"America/Virgin":                   "America/St_Thomas",
	"America/Yellowknife":              "America/Edmonton",
	"Antarctica/South_Pole":            "Antarctica/McMurdo",
	"Asia/Ashkhabad":                   "Asia/Ashgabat",
	"Asia/Calcutta":                    "Asia/Kolkata",
	"Asia/Choibalsan":                  "Asia/Ulaanbaatar",
	"Asia/Chongqing":                   "Asia/Shanghai",
	"Asia/Chungking":                   "Asia/Shanghai",
	"Asia/Dacca":                       "Asia/Dhaka",
	"Asia/Harbin":                      "Asia/Shanghai",
	"Asia/Istanbul":                    "Europe/Istanbul",
	"Asia/Kashgar":                     "Asia/Urumqi",
	"Asia/Katmandu":                    "Asia/Kathmandu",
	"Asia/Macao":                       "Asia/Macau",
	"Asia/Rangoon":                     "Asia/Yangon",
	"Asia/Saigon":                      "Asia/Ho_Chi_Minh",
	"Asia/Tel_Aviv":                    "Asia/Jerusalem",
	"Asia/Thimbu":                      "Asia/Thimphu",
	"Asia/Ujung_Pandang":               "Asia/Makassar",
	"Asia/Ulan_Bator":                  "Asia/Ulaanbaatar",
	"Atlantic/Faeroe":                  "Atlantic/Faroe",
	"Atlantic/Jan_Mayen":               "Arctic/Longyearbyen",
	"Australia/ACT":                    "Australia/Sydney",
	"Australia/Canberra":               "Australia/Sydney",
	"Australia/Currie":                 "Australia/Hobart",
	"Australia/LHI":                    "Australia/Lord_Howe",
	"Australia/NSW":                    "Australia/Sydney",
	"Australia/North":                  "Australia/Darwin",
	"Australia/Queensland":             "Australia/Brisbane",
	"Australia/South":                  "Australia/Adelaide",
	"Australia/Tasmania":               "Australia/Hobart",
	"Australia/Victoria":               "Australia/Melbourne",
	"Australia/West":                   "Australia/Perth",
	"Australia/Yancowinna":             "Australia/Broken_Hill",
	"Brazil/Acre":                      "America/Rio_Branco",
	"Brazil/DeNoronha":                 "America/Noronha",
	"Brazil/East":                      "America/Sao_Paulo",
	"Brazil/West":                      "America/Manaus",
	"Canada/Atlantic":                  "America/Halifax",
	"Canada/Central":                   "America/Winnipeg",
	"Canada/Eastern":                   "America/Toronto",
	"Canada/Mountain":                  "America/Edmonton",
	"Canada/Newfoundland":              "America/St_Johns",
	"Canada/Pacific":                   "America/Vancouver",
	"Canada/Saskatchewan":              "America/Regina",
	"Canada/Yukon":                     "America/Whitehorse",
	"Chile/Continental":                "America/Santiago",
	"Chile/EasterIsland":               "Pacific/Easter",
	"Cuba":                             "America/Havana",
	"Egypt":                            "Africa/Cairo",
	"Eire":                             "Europe/Dublin",
	"Europe/Belfast":                   "Europe/London",
	"Europe/Kiev":                      "Europe/Kyiv",
	"Europe/Nicosia":                   "Asia/Nicosia",
	"Europe/Tiraspol":                  "Europe/Chisinau",
	"Europe/Uzhgorod":                  "Europe/Kyiv",
	"Europe/Zaporozhye":                "Europe/Kyiv",
	"GB":                               "Europe/London",
	"GB-Eire":                          "Europe/London",
	"Hongkong":                         "Asia/Hong_Kong",
	"Iceland":                          "Atlantic/Reykjavik",
	"Iran":                             "Asia/Tehran",
	"Israel":                           "Asia/Jerusalem",
	"Jamaica":                          "America/Jamaica",
	"Japan":                            "Asia/Tokyo",
	"Kwajalein":                        "Pacific/Kwajalein",
	"Libya":                            "Africa/Tripoli",
	"Mexico/BajaNorte":                 "America/Tijuana",
	"Mexico/BajaSur":                   "America/Mazatlan",
	"Mexico/General":                   "America/Mexico_City",
	"NZ":                               "Pacific/Auckland",
	"NZ-CHAT":                          "Pacific/Chatham",
	"Navajo":                           "America/Denver",
	"PRC":                              "Asia/Shanghai",
	"Pacific/Enderbury":                "Pacific/Kanton",
	"Pacific/Johnston":                 "Pacific/Honolulu",
	"Pacific/Ponape":                   "Pacific/Pohnpei",
	"Pacific/Samoa":                    "Pacific/Pago_Pago",
	"Pacific/Truk":                     "Pacific/Chuuk",
	"Pacific/Yap":                      "Pacific/Chuuk",
	"Poland":                           "Europe/Warsaw",
	"Portugal":                         "Europe/Lisbon",
	"ROC":                              "Asia/Taipei",
	"ROK":                              "Asia/Seoul",
	"Singapore":                        "Asia/Singapore",
	"Turkey":                           "Europe/Istanbul",
	"US/Alaska":                        "America/Anchorage",
	"US/Aleutian":                      "America/Adak",
	"US/Arizona":                       "America/Phoenix",
	"US/Central":                       "America/Chicago",
	"US/East-Indiana":                  "America/Indiana/Indianapolis",
	"US/Eastern":                       "America/New_York",
	"US/Hawaii":                        "Pacific/Honolulu",
	"US/Indiana-Starke":                "America/Indiana/Knox",
	"US/Michigan":                      "America/Detroit",
	"US/Mountain":                      "America/Denver",
	"US/Pacific":                       "America/Los_Angeles",
	"US/Samoa":                         "Pacific/Pago_Pago",
	"W-SU":                             "Europe/Moscow",
}

// utcNames is every name of UTC.
//
//nolint:misspell // zone names
var utcNames = []string{
	"UTC", "Etc/UTC", "UCT", "Etc/UCT", "Zulu", "Etc/Zulu", "Universal", "Etc/Universal",
	"GMT", "Etc/GMT", "GMT0", "Etc/GMT0", "GMT+0", "Etc/GMT+0", "GMT-0", "Etc/GMT-0",
	"Greenwich", "Etc/Greenwich",
}
