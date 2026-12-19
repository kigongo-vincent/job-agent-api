// Package skills finds the skills an advert names and gives each one a single
// spelling, so "React.js", "ReactJS" and "react" all count as React.
package skills

import (
	"regexp"
	"slices"
	"strings"
)

// known lists each skill followed by its other spellings. Spellings match
// whole words in any case.
var known = [][]string{
	{"JavaScript", "js", "ecmascript", "es6"}, {"TypeScript"}, {"Python"}, {"Go", "golang"}, {"Java"}, {"Kotlin"}, {"Swift"}, {"Objective-C"},
	{"PHP"}, {"Ruby"}, {"Rust"}, {"Scala"}, {"Elixir"}, {"Perl"}, {"C++", "cpp"}, {"C#", "csharp", "c sharp"}, {"Dart"}, {"Solidity"}, {"MATLAB"}, {"Bash", "shell scripting"}, {"PowerShell"},
	{"HTML", "html5"}, {"CSS", "css3"}, {"Sass", "scss"}, {"Tailwind CSS", "tailwind", "tailwindcss"}, {"Bootstrap"},
	{"React", "react.js", "reactjs"}, {"React Native", "react-native"}, {"Next.js", "nextjs"}, {"Vue", "vue.js", "vuejs"}, {"Nuxt", "nuxt.js", "nuxtjs"}, {"Angular", "angularjs", "angular.js"}, {"Svelte", "sveltekit"}, {"Redux"}, {"jQuery"},
	{"Node.js", "nodejs", "node js", "node"}, {"Express.js", "expressjs"}, {"NestJS", "nest.js"}, {"Django"}, {"Flask"}, {"FastAPI"}, {"Laravel"}, {"Symfony"}, {"WordPress"}, {"Shopify"}, {"Magento", "adobe commerce"}, {"Drupal"}, {"CodeIgniter"}, {"OpenStack"}, {"Ruby on Rails", "rails", "ror"}, {"Spring Boot", "spring framework", "springboot"}, {"Hibernate"}, {".NET", "dotnet", ".net core", "asp.net"}, {"Flutter"}, {"Android"}, {"iOS"},
	{"SQL"}, {"PostgreSQL", "postgres"}, {"MySQL"}, {"MariaDB"}, {"SQL Server", "mssql", "ms sql"}, {"Oracle"}, {"SQLite"}, {"MongoDB", "mongo"}, {"Redis"}, {"Elasticsearch", "elastic search"}, {"OpenSearch"}, {"Cassandra"}, {"DynamoDB"}, {"Firebase", "firestore"}, {"Supabase"}, {"Snowflake"}, {"BigQuery"}, {"Redshift"}, {"Databricks"},
	{"AWS", "amazon web services"}, {"Azure"}, {"Google Cloud", "gcp", "google cloud platform"}, {"Cloudflare"}, {"Docker"}, {"Kubernetes", "k8s"}, {"Helm"}, {"Terraform"}, {"Ansible"}, {"Jenkins"}, {"GitHub Actions"}, {"CI/CD", "continuous integration"}, {"Linux"}, {"Nginx"}, {"Prometheus"}, {"Grafana"}, {"Datadog"}, {"Serverless"},
	{"Git", "github", "gitlab", "bitbucket"}, {"GraphQL"}, {"REST APIs", "rest api", "restful", "restful api", "restful apis"}, {"gRPC"}, {"WebSockets", "websocket"}, {"Microservices"}, {"Kafka"}, {"RabbitMQ"}, {"OAuth"},
	{"Machine learning"}, {"Deep learning"}, {"LLMs", "llm", "large language models"}, {"Generative AI", "genai"}, {"RAG"}, {"LangChain"}, {"PyTorch"}, {"TensorFlow"}, {"scikit-learn"}, {"Pandas"}, {"NumPy"}, {"NLP", "natural language processing"}, {"Computer vision"}, {"Apache Spark", "spark", "pyspark"}, {"Airflow"}, {"dbt"}, {"ETL"}, {"Power BI", "powerbi"}, {"Tableau"}, {"Looker"}, {"Data analysis", "data analytics"}, {"Statistics"}, {"SPSS"}, {"Stata"},
	{"Cypress"}, {"Playwright"}, {"Selenium"}, {"Jest"}, {"Unit testing", "unit tests"}, {"Test automation", "automated testing"}, {"QA", "quality assurance"},
	{"Figma"}, {"Sketch"}, {"Photoshop"}, {"Illustrator"}, {"Adobe XD"}, {"Premiere Pro"}, {"InDesign"}, {"After Effects"}, {"UX design", "user experience", "ux"}, {"UI design", "user interface", "ui"}, {"Graphic design"}, {"Video editing"}, {"AutoCAD"}, {"Revit"}, {"ArcGIS", "gis"},
	{"Quantity surveying", "quantity surveyor", "quantity survey"}, {"Bills of quantities", "bill of quantities", "bills of quantity", "boq", "boqs"}, {"Cost estimation", "cost estimating", "cost estimates", "cost estimate"}, {"Cost control", "cost management"}, {"Contract administration", "contract management", "contracts management"}, {"Tendering", "tender documents", "tender documentation"}, {"Construction management"}, {"Site supervision", "site inspection", "site inspections"}, {"FIDIC"}, {"BIM", "building information modeling", "building information modelling"}, {"ArchiCAD"}, {"SketchUp"}, {"Civil 3D"}, {"ETABS"}, {"Bluebeam"}, {"CostX"}, {"WinQS"}, {"Primavera", "primavera p6"}, {"Microsoft Project", "ms project"}, {"Structural design", "structural engineering"}, {"Land surveying", "land survey"}, {"Health and safety", "occupational health and safety", "hse"},
	{"Agile"}, {"Scrum"}, {"Kanban"}, {"Jira"}, {"UML"}, {"Project management"}, {"Product management"}, {"Stakeholder management"}, {"Monitoring and evaluation", "m&e", "monitoring & evaluation"},
	{"Salesforce"}, {"HubSpot"}, {"Dynamics 365", "microsoft dynamics"}, {"SAP"}, {"ServiceNow"}, {"Odoo"}, {"NetSuite"}, {"ERP"}, {"CRM"},
	{"Networking", "tcp/ip"}, {"Cybersecurity", "cyber security", "information security"}, {"Penetration testing"}, {"SIEM"}, {"Active Directory"}, {"CCNA"}, {"IT support", "technical support", "help desk", "helpdesk"},
	{"Microsoft Excel", "ms excel", "spreadsheets"}, {"Microsoft Office", "ms office", "office suite"}, {"Accounting", "bookkeeping"}, {"QuickBooks"}, {"Financial reporting"}, {"Financial modelling", "financial modeling"}, {"Budgeting"}, {"Auditing", "internal audit"}, {"Payroll"}, {"Taxation"}, {"Procurement"}, {"Logistics"}, {"Inventory management"}, {"Recruitment"},
	{"SEO"}, {"Content marketing"}, {"Digital marketing"}, {"Social media"}, {"Google Analytics"}, {"Copywriting"}, {"Customer service", "customer support", "customer care"}, {"Sales"}, {"Business development"}, {"Market research"}, {"Data entry"}, {"Grant writing", "proposal writing"}, {"Public health"}, {"First aid"}, {"Nursing"}, {"Teaching"},
}

// cased skills are also ordinary words, so they count only where they're
// plainly a skill: beside a comma or slash, or before a word like "developer".
var cased = map[string]*regexp.Regexp{
	"Go":              listed("Go"),
	"R":               listed("R"),
	"C":               listed("C"),
	"Microsoft Excel": regexp.MustCompile(`\bExcel\b`),
	"REST APIs":       regexp.MustCompile(`\bREST\b`),
	"Express.js":      listed("Express"),
}

func listed(name string) *regexp.Regexp {
	return regexp.MustCompile(`[,/(]\s*(?:(?:and|or)\s+)?` + name + `\s*(?:[,/).;]|$|\s(?:and|or)\b)|\b` + name + `\s*[,/]\s*[A-Z]|\b` + name + `(?:\s+\w+)?\s+(?i:developer|engineer|programmer|programming|backend)`)
}

const longest = 4

var names = func() map[string]string {
	m := map[string]string{}
	for _, spellings := range known {
		for _, s := range spellings {
			m[strings.ToLower(s)] = spellings[0]
		}
	}

	delete(m, "go") // an ordinary word; see cased

	return m
}()

// broad skills are only added when they're all an advert names.
var broad = map[string]bool{"UI design": true, "UX design": true, "Sales": true, "Oracle": true, "Networking": true, "Statistics": true, "Teaching": true, "Logistics": true}

// Canonical is the one spelling used for a skill. Unknown skills keep theirs.
func Canonical(name string) string {
	name = strings.TrimSpace(name)
	switch name {
	case "Go", "go", "GO":
		return "Go"
	}
	if known, ok := names[strings.ToLower(name)]; ok {
		return known
	}

	return name
}

// implies lists skills someone must have to have the one named.
var implies = map[string][]string{
	"TypeScript": {"JavaScript"}, "React": {"JavaScript"}, "Vue": {"JavaScript"}, "Angular": {"TypeScript", "JavaScript"}, "Svelte": {"JavaScript"}, "Node.js": {"JavaScript"},
	"Next.js": {"React", "JavaScript"}, "Nuxt": {"Vue", "JavaScript"}, "React Native": {"React", "JavaScript"}, "Express.js": {"Node.js", "JavaScript"}, "NestJS": {"Node.js", "TypeScript", "JavaScript"},
	"Django": {"Python"}, "Flask": {"Python"}, "FastAPI": {"Python"}, "Laravel": {"PHP"}, "Symfony": {"PHP"}, "CodeIgniter": {"PHP"}, "Ruby on Rails": {"Ruby"}, "Spring Boot": {"Java"}, "Flutter": {"Dart"},
	"PostgreSQL": {"SQL"}, "MySQL": {"SQL"}, "SQL Server": {"SQL"}, "MariaDB": {"SQL"}, "SQLite": {"SQL"}, "Tailwind CSS": {"CSS"}, "Sass": {"CSS"}, "Bootstrap": {"CSS"}, "GitHub Actions": {"CI/CD", "Git"},
}

// With adds the skills that the given ones can't be had without.
func With(names []string) []string {
	out := slices.Clone(names)
	for _, name := range names {
		for _, implied := range implies[name] {
			if !slices.Contains(out, implied) {
				out = append(out, implied)
			}
		}
	}

	return out
}

// Mention is a skill named in a text, and where.
type Mention struct {
	Name       string
	Start, End int
	// Broad skills, like sales, are often only words in passing.
	Broad bool
}

var word = regexp.MustCompile(`[\p{L}\p{N}.+#&/-]+`)

// Mentions finds every skill a text names, in order.
func Mentions(text string) []Mention {
	var found []Mention
	at := word.FindAllStringIndex(text, -1)
	words := make([]string, len(at))
	for i, w := range at {
		words[i] = strings.ToLower(text[w[0]:w[1]])
	}
	for i := 0; i < len(words); i++ {
		if name, n := longestAt(words[i:]); n > 0 {
			found = append(found, Mention{name, at[i][0], at[i+n-1][1], broad[name]})
			i += n - 1
			continue
		}
		// "React/Node" and "Python-based" name skills inside one word.
		if !strings.ContainsAny(words[i], "/-") {
			continue
		}
		start := at[i][0]
		for part := range strings.SplitAfterSeq(text[at[i][0]:at[i][1]], "/") {
			piece, _, _ := strings.Cut(strings.TrimSuffix(part, "/"), "-")
			piece = strings.Trim(piece, "&.")
			if name, ok := names[strings.ToLower(piece)]; ok {
				found = append(found, Mention{name, start, start + len(piece), broad[name]})
			}
			start += len(part)
		}
	}
	for name, pattern := range cased {
		for _, m := range pattern.FindAllStringSubmatchIndex(text, -1) {
			literal := map[string]string{"Microsoft Excel": "Excel", "REST APIs": "REST", "Express.js": "Express"}[name]
			if literal == "" {
				literal = name
			}
			start := m[0] + strings.Index(text[m[0]:m[1]], literal)
			if !slices.ContainsFunc(found, func(f Mention) bool { return f.Start <= start && start < f.End }) {
				found = append(found, Mention{name, start, start + len(literal), false})
			}
		}
	}
	slices.SortFunc(found, func(a, b Mention) int { return a.Start - b.Start })

	return found
}

// Find lists up to limit skills named in the texts, in the order they appear.
// Put the most telling text first, such as the requirements.
func Find(limit int, texts ...string) []string {
	var found, weak []string
	for _, text := range texts {
		for _, m := range Mentions(text) {
			if m.Broad {
				if !slices.Contains(weak, m.Name) {
					weak = append(weak, m.Name)
				}
			} else if !slices.Contains(found, m.Name) {
				found = append(found, m.Name)
			}
		}
	}
	if len(found) < 3 {
		found = append(found, weak...)
	}

	return found[:min(limit, len(found))]
}

// longestAt matches the longest skill starting at the first word.
func longestAt(words []string) (string, int) {
	for n := min(longest, len(words)); n > 0; n-- {
		phrase := strings.Join(words[:n], " ")
		if name, ok := names[phrase]; ok {
			return name, n
		}
		if name, ok := names[strings.TrimRight(phrase, ".&/-")]; ok {
			return name, n
		}
	}

	return "", 0
}
