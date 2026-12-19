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
	{"Node.js", "nodejs", "node js", "node"}, {"Express.js", "expressjs"}, {"NestJS", "nest.js"}, {"Django"}, {"Flask"}, {"FastAPI"}, {"Laravel"}, {"Symfony"}, {"WordPress"}, {"Shopify"}, {"Ruby on Rails", "rails", "ror"}, {"Spring Boot", "spring framework", "springboot"}, {"Hibernate"}, {".NET", "dotnet", ".net core", "asp.net"}, {"Flutter"}, {"Android"}, {"iOS"},
	{"SQL"}, {"PostgreSQL", "postgres"}, {"MySQL"}, {"MariaDB"}, {"SQL Server", "mssql", "ms sql"}, {"Oracle"}, {"SQLite"}, {"MongoDB", "mongo"}, {"Redis"}, {"Elasticsearch", "elastic search"}, {"OpenSearch"}, {"Cassandra"}, {"DynamoDB"}, {"Firebase", "firestore"}, {"Supabase"}, {"Snowflake"}, {"BigQuery"}, {"Redshift"}, {"Databricks"},
	{"AWS", "amazon web services"}, {"Azure"}, {"Google Cloud", "gcp", "google cloud platform"}, {"Cloudflare"}, {"Docker"}, {"Kubernetes", "k8s"}, {"Helm"}, {"Terraform"}, {"Ansible"}, {"Jenkins"}, {"GitHub Actions"}, {"GitLab"}, {"CI/CD", "continuous integration"}, {"Linux"}, {"Nginx"}, {"Prometheus"}, {"Grafana"}, {"Datadog"}, {"Serverless"},
	{"Git"}, {"GraphQL"}, {"REST APIs", "rest api", "restful", "restful api", "restful apis"}, {"gRPC"}, {"WebSockets", "websocket"}, {"Microservices"}, {"Kafka"}, {"RabbitMQ"}, {"OAuth"},
	{"Machine learning"}, {"Deep learning"}, {"LLMs", "llm", "large language models"}, {"Generative AI", "genai"}, {"RAG"}, {"LangChain"}, {"PyTorch"}, {"TensorFlow"}, {"scikit-learn"}, {"Pandas"}, {"NumPy"}, {"NLP", "natural language processing"}, {"Computer vision"}, {"Apache Spark", "spark", "pyspark"}, {"Airflow"}, {"dbt"}, {"ETL"}, {"Power BI", "powerbi"}, {"Tableau"}, {"Looker"}, {"Data analysis", "data analytics"}, {"Statistics"}, {"SPSS"}, {"Stata"},
	{"Cypress"}, {"Playwright"}, {"Selenium"}, {"Jest"}, {"Unit testing", "unit tests"}, {"Test automation", "automated testing"}, {"QA", "quality assurance"},
	{"Figma"}, {"Sketch"}, {"Photoshop"}, {"Illustrator"}, {"InDesign"}, {"After Effects"}, {"UX design", "user experience", "ux"}, {"UI design", "user interface", "ui"}, {"Graphic design"}, {"Video editing"}, {"AutoCAD"}, {"Revit"}, {"ArcGIS", "gis"},
	{"Agile"}, {"Scrum"}, {"Kanban"}, {"Jira"}, {"Project management"}, {"Product management"}, {"Stakeholder management"}, {"Monitoring and evaluation", "m&e", "monitoring & evaluation"},
	{"Salesforce"}, {"HubSpot"}, {"Dynamics 365", "microsoft dynamics"}, {"SAP"}, {"ServiceNow"}, {"Odoo"}, {"ERP"}, {"CRM"},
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

var word = regexp.MustCompile(`[\p{L}\p{N}.+#&/-]+`)

// Find lists up to limit skills named in the texts, in the order they appear.
// Put the most telling text first, such as the requirements.
func Find(limit int, texts ...string) []string {
	var found, weak []string
	add := func(name string) {
		if broad[name] {
			if !slices.Contains(weak, name) {
				weak = append(weak, name)
			}
		} else if !slices.Contains(found, name) {
			found = append(found, name)
		}
	}
	for _, text := range texts {
		words := word.FindAllString(text, -1)
		for i := range words {
			words[i] = strings.ToLower(words[i])
		}
		for i := 0; i < len(words); i++ {
			if name, n := at(words[i:]); n > 0 {
				add(name)
				i += n - 1
				continue
			}
			// "React/Node" and "Python-based" name skills inside one word.
			for _, part := range strings.FieldsFunc(words[i], func(r rune) bool { return r == '/' || r == '-' }) {
				if name, ok := names[strings.Trim(part, ".&")]; ok && strings.ContainsAny(words[i], "/-") {
					add(name)
				}
			}
		}
		for name, pattern := range cased {
			if pattern.MatchString(text) {
				add(name)
			}
		}
	}
	if len(found) < 3 {
		found = append(found, weak...)
	}

	return found[:min(limit, len(found))]
}

// at matches the longest skill starting at the first word.
func at(words []string) (string, int) {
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
