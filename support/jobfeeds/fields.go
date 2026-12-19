package jobfeeds

import (
	"regexp"
	"slices"
)

// field is a line of work and the categories the Ugandan boards file it under.
// Every category is one the board links to itself.
type field struct {
	name           string
	titles         *regexp.Regexp
	brighterMonday []string
	greatUganda    []string
	jobline        []string
}

var software = field{
	name:           "software",
	titles:         regexp.MustCompile(`(?i)\b(software|developer|programmer|web|it|ict|data (scientist|engineer|analyst)|cyber ?security|devops|network|cloud|back.?end|front.?end|full.?stack|mobile|qa|systems? (admin\w*|analyst))\b`),
	brighterMonday: []string{"software-data"},
	greatUganda:    []string{"computer-it-jobs-in-uganda-13"},
	jobline:        []string{"information-technology-it-and-data-jobs-in-uganda"},
}

// fields are tried in order; a title belongs to the first one it matches.
var fields = []field{
	{
		name:           "construction",
		titles:         regexp.MustCompile(`(?i)survey(or|ing)|\bconstruction|\barchitect(ural)?( assistant| technician)?$|\b(civil|structural|site|building|cost|highway|roads?|geotechnical|water) (engineer|technician|supervisor|manager|foreman|inspector|estimator)|\b(estimator|foreman|mason|carpenter|plumber|welder|clerk of works|dra(ughts|fts)man)\b`),
		brighterMonday: []string{"building-architecture", "engineering-technology"},
		greatUganda:    []string{"construction-jobs-in-uganda-14", "engineering-jobs-in-uganda-10"},
	},
	{
		name:           "office",
		titles:         regexp.MustCompile(`(?i)\b(data entry|secretary|receptionist|personal assistant|office|administrat(ive|or|ion)|clerk|front desk)\b`),
		brighterMonday: []string{"admin-office"},
		greatUganda:    []string{"administrative-jobs-in-uganda-2"},
		jobline:        []string{"business-administration-jobs-in-uganda"},
	},
	software,
	{
		name:           "engineering",
		titles:         regexp.MustCompile(`(?i)\b(mechanical|electrical|chemical|industrial|process|field|maintenance|production|petroleum|mining|solar|biomedical|agricultural|telecom\w*) engineer|\b(technician|mechanic|electrician|machine operator)\b|engineer`),
		brighterMonday: []string{"engineering-technology"},
		greatUganda:    []string{"engineering-jobs-in-uganda-10", "technician-jobs-in-uganda-52"},
	},
	{
		name:           "finance",
		titles:         regexp.MustCompile(`(?i)\b(account(ant|s|ing)|audit\w*|financ\w*|tax|bank\w*|cashier|credit|loans?|teller|bookkeeper|treasury)\b`),
		brighterMonday: []string{"accounting-auditing-finance"},
		greatUganda:    []string{"accounting-finance-jobs-in-uganda-1", "banking-finance-jobs-in-uganda-7"},
		jobline:        []string{"accounting-jobs-in-uganda", "finance-jobs-in-uganda"},
	},
	{
		name:           "health",
		titles:         regexp.MustCompile(`(?i)\b(nurs\w*|doctor|medical|clinic\w*|pharmac\w*|health|midwife|laborator\w*|dent\w*|radiograph\w*|physio\w*)\b`),
		brighterMonday: []string{"medical-pharmaceutical"},
		greatUganda:    []string{"health-medicine-jobs-in-uganda-26"},
	},
	{
		name:           "education",
		titles:         regexp.MustCompile(`(?i)\b(teach\w*|lecturer|tutor|education\w*|instructor|trainer|school|librarian)\b`),
		brighterMonday: []string{"research-teaching-training"},
		greatUganda:    []string{"education-academic-teaching-jobs-in-uganda-19"},
	},
	{
		name:           "people",
		titles:         regexp.MustCompile(`(?i)\b(human resources?|hr|recruit\w*|talent|payroll)\b`),
		brighterMonday: []string{"human-resources"},
		greatUganda:    []string{"human-resource-jobs-in-uganda-28"},
	},
	{
		name:           "legal",
		titles:         regexp.MustCompile(`(?i)\b(legal|lawyer|advocate|attorney|paralegal|compliance)\b`),
		brighterMonday: []string{"legal-services"},
		greatUganda:    []string{"legal-jobs-in-uganda-32"},
	},
	{
		name:           "logistics",
		titles:         regexp.MustCompile(`(?i)\b(driver|logistics?|procurement|supply chain|stores?|storekeeper|warehouse|fleet|transport|inventory)\b`),
		brighterMonday: []string{"supply-chain-procurement", "driver-transport-services"},
		greatUganda:    []string{"logistics-transportation-procurement-jobs-in-uganda-33"},
	},
	{
		name:           "hospitality",
		titles:         regexp.MustCompile(`(?i)\b(chef|cook|wait(er|ress)|hotel|hospitality|barista|housekeep\w*|catering|baker|tour\w*)\b`),
		brighterMonday: []string{"hospitality-leisure", "food-services-catering"},
		greatUganda:    []string{"hospitality-chef-cook-jobs-in-uganda-73"},
	},
	{
		name:           "customers",
		titles:         regexp.MustCompile(`(?i)\b(customer|call cent(er|re)|client (service|support))\b`),
		brighterMonday: []string{"customer-service-support"},
		greatUganda:    []string{"customer-service-jobs-in-uganda-16"},
	},
	{
		name:           "design",
		titles:         regexp.MustCompile(`(?i)\b(design\w*|graphics?|creative|video\w*|photograph\w*|animator|ui|ux)\b`),
		brighterMonday: []string{"creative-design"},
		greatUganda:    []string{"design-jobs-in-uganda-18"},
	},
	{
		name:           "sales and marketing",
		titles:         regexp.MustCompile(`(?i)\b(sales|marketing|marketer|brand|seo|social media|communications?|public relations|business development|journalist|content)\b`),
		brighterMonday: []string{"sales", "marketing-communications"},
		greatUganda:    []string{"marketing-jobs-in-uganda-37", "sales-jobs-in-uganda-49"},
		jobline:        []string{"sales-and-marketing-jobs-in-uganda"},
	},
	{
		name:           "agriculture",
		titles:         regexp.MustCompile(`(?i)\b(agri\w*|agronom\w*|farm\w*|forest\w*|veterinar\w*|environment\w*)\b`),
		brighterMonday: []string{"farming-agriculture"},
		greatUganda:    []string{"environment,-forestry-and-agriculture-jobs-in-uganda-59"},
	},
	{
		name:           "development",
		titles:         regexp.MustCompile(`(?i)\b(program(me)?s?|projects?|monitoring|m&e|meal|community|social work\w*|humanitarian|field officer|research\w*|grants?)\b`),
		brighterMonday: []string{"community-social-services", "product-project-management"},
		greatUganda:    []string{"ngo-non-government-organisations-jobs-in-uganda-61", "data,-monitoring,-and-research-jobs-in-uganda-47"},
		jobline:        []string{"ngo-non-government-organisations-jobs-in-uganda", "social-sciences-jobs-in-uganda"},
	},
	{
		name:           "management",
		titles:         regexp.MustCompile(`(?i)\b(manager|director|operations|head|supervisor|coordinator)\b`),
		brighterMonday: []string{"management-business-development", "operations"},
		greatUganda:    []string{"management-jobs-in-uganda-35"},
		jobline:        []string{"management-jobs-in-uganda"},
	},
}

// pagesFor lists the pages of a board that cover the roles wanted. Work other
// than software also gets the board's newest jobs of every kind, since boards
// file those less strictly and some have no category for them.
func pagesFor(terms []string, categories func(field) []string, category func(string) string, newest string) []string {
	if len(terms) == 0 {
		terms = []string{"software"}
	}
	var pages []string
	add := func(page string) {
		if !slices.Contains(pages, page) {
			pages = append(pages, page)
		}
	}
	everything := false
	for _, term := range terms {
		i := slices.IndexFunc(fields, func(f field) bool { return f.titles.MatchString(term) })
		if i < 0 {
			everything = true
			continue
		}
		for _, c := range categories(fields[i]) {
			add(category(c))
		}
		everything = everything || fields[i].name != software.name
	}
	if everything {
		add(newest)
	}

	return pages
}
