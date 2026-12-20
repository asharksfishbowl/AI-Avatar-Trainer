package learning

import (
	"fmt"
	"time"
)

// Template is a starter course any organization can copy and edit.
type Template struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Audiences string `json:"audiences"`
	build     func() Course
}

// Templates lists the built-in starter courses.
func Templates() []Template {
	return []Template{
		{
			ID:        "de-escalation",
			Title:     "De-escalation and Difficult Conversations",
			Summary:   "The CALM method, a graded checkpoint, and a live role-play tailored to police, law firm or corporate learners.",
			Audiences: "Law enforcement · Law firms · Corporate & HR",
			build:     deEscalationCourse,
		},
		{
			ID:        "blank",
			Title:     "Blank course",
			Summary:   "One lesson and one checkpoint to start from scratch.",
			Audiences: "Any organization",
			build:     blankCourse,
		},
	}
}

// CourseFromTemplate returns an unsaved course for orgID built from a template.
func CourseFromTemplate(templateID, orgID string) (*Course, error) {
	for _, t := range Templates() {
		if t.ID == templateID {
			c := t.build()
			c.OrgID = orgID
			c.TemplateID = t.ID
			return &c, nil
		}
	}
	return nil, fmt.Errorf("unknown template %q", templateID)
}

// SeedDemo creates a demo organization with a published course when the
// database is empty, so a fresh install has something to click through.
func SeedDemo(db *DB, theme, mode string) error {
	if len(db.ListOrgs()) > 0 {
		return nil
	}
	org, err := db.SaveOrg(&Org{
		ID:       "demo",
		Name:     "Demo Organization",
		Industry: "corporate",
		Branding: NormalizeBranding(Branding{
			ProductName:       "Training Academy",
			CertificateSigner: "Director of Training",
		}, "Training Academy", theme, mode),
	})
	if err != nil {
		return err
	}
	c, err := CourseFromTemplate("de-escalation", org.ID)
	if err != nil {
		return err
	}
	c.Status = StatusPublished
	_, err = db.SaveCourse(c)
	return err
}

func blankCourse() Course {
	return Course{
		Title:            "Untitled course",
		Description:      "Describe what learners will be able to do after this course.",
		EstimatedMinutes: 10,
		PassingScore:     70,
		Status:           StatusDraft,
		Instructor:       Instructor{Name: "Your instructor", Title: "Trainer", Style: "Clear, friendly and brief.", NuancePersonaID: "mira"},
		Knowledge:        []string{"Add the facts the instructor may use to answer questions, one per line."},
		Chapters: []Chapter{
			{
				ID:        "welcome",
				Title:     "Welcome",
				Kind:      KindLesson,
				Narration: "Welcome to this course. Replace this narration with your script, or paste the link to a recorded video.",
				KeyPoints: []string{"What this course covers", "How long it takes", "How you will be assessed"},
			},
			{
				ID:          "check-1",
				Title:       "Quick check",
				Kind:        KindCheckpoint,
				Question:    "In your own words, what is the most important idea from this course?",
				IdealAnswer: "Describe the key idea you want learners to repeat back.",
				Rubric: []Criterion{
					{ID: "key-idea", Label: "States the key idea", Keywords: []string{"key", "idea"}},
				},
			},
		},
		CreatedAt: time.Now().UTC(),
	}
}

func deEscalationCourse() Course {
	avoidPressure := Criterion{
		ID:          "no-escalation",
		Label:       "Avoids threats, orders and dismissive language",
		Description: "No 'calm down', ultimatums, blame, sarcasm or 'that's policy' brush-offs.",
		Keywords:    []string{"calm down", "you need to", "or else", "not my problem", "whatever", "that's policy", "because i said", "shut up", "last warning", "your fault"},
		Avoid:       true,
		Weight:      2,
	}
	acknowledge := Criterion{
		ID:          "acknowledge",
		Label:       "Acknowledges the emotion",
		Description: "Names what the person feels and why, before problem-solving.",
		Keywords:    []string{"sounds like", "frustrat", "upset", "i hear", "i understand", "i can see", "makes sense", "i get it", "that's hard", "angry", "stress"},
		Weight:      2,
	}
	openQuestions := Criterion{
		ID:          "open-questions",
		Label:       "Asks open questions and listens",
		Description: "Invites the person to explain and reflects back what they said.",
		Keywords:    []string{"what happened", "tell me", "help me understand", "walk me through", "what would", "how can", "what's going on", "so what you're saying", "if i understand"},
		Weight:      2,
	}
	options := Criterion{
		ID:          "options",
		Label:       "Moves to options and a clear next step",
		Description: "Offers choices and agrees on what happens next.",
		Keywords:    []string{"option", "choice", "could we", "what if", "next step", "here's what i can", "let's", "would it help", "we can"},
		Weight:      2,
	}

	return Course{
		Title:            "De-escalation and Difficult Conversations",
		Subtitle:         "Lower the temperature, keep control, reach a next step",
		Description:      "Learn the four-step CALM method for tense conversations, check your understanding, then practice with an upset person played by an AI avatar. The role-play adapts to your workplace: a call for service, a client meeting, or a conversation with an employee.",
		Category:         "Communication",
		EstimatedMinutes: 25,
		CreditHours:      0.5,
		PassingScore:     70,
		Status:           StatusDraft,
		Instructor: Instructor{
			Name:            "Mira Shaw",
			Title:           "Communication and Conflict Coach",
			Style:           "Warm, calm and practical. Short sentences. Uses real-world examples. Never lectures.",
			NuancePersonaID: "mira",
		},
		Knowledge: []string{
			"CALM is the course's four-step method: Center yourself, Acknowledge, Listen to understand, Move to options.",
			"Center yourself: slow your breathing, lower your volume and pace, relax your posture, and give physical space when it is safe.",
			"Acknowledge: name the emotion and the concern before solving anything, for example 'It sounds like you're frustrated because you've been waiting.'",
			"Listen to understand: ask open questions, let the person finish, then paraphrase what you heard.",
			"Move to options: offer two or three realistic choices and agree on one clear next step.",
			"Phrases that raise tension include 'calm down', 'you need to', 'that's policy', ultimatums, sarcasm, and blame.",
			"People can't take in information while they are flooded with emotion; acknowledgement lowers arousal so problem-solving becomes possible.",
			"Choices restore a sense of control, which reduces resistance.",
			"Safety comes first: de-escalation never replaces your organization's safety procedures or policies.",
			"This course is general communication training. It is not legal advice and does not replace agency policy or firm guidance.",
		},
		Tracks: []Track{
			{ID: "law_enforcement", Label: "Law enforcement", Description: "Practice with a frustrated resident during a call for service."},
			{ID: "legal", Label: "Law firm", Description: "Practice with an upset client after a setback in their case."},
			{ID: "corporate", Label: "Corporate & HR", Description: "Practice with a frustrated employee raising a concern."},
		},
		Chapters: []Chapter{
			{
				ID:    "why-it-matters",
				Title: "Why de-escalation matters",
				Kind:  KindLesson,
				Narration: "Welcome. Every job that involves people eventually involves upset people. " +
					"A resident who feels targeted, a client who just got bad news, an employee who feels ignored. " +
					"When emotions run high, people literally can't process information well. " +
					"So arguing facts, quoting policy, or telling someone to calm down usually makes things worse. " +
					"De-escalation is the skill of lowering the temperature first, so that a real conversation becomes possible. " +
					"It protects you, it protects the other person, and it protects your organization's reputation. " +
					"In this course you'll learn a simple four-step method, check your understanding, and then practice it with an AI role-play partner.",
				KeyPoints: []string{
					"Strong emotion blocks problem-solving",
					"Arguing, ordering or quoting policy raises tension",
					"Lower the temperature first, then solve the problem",
					"You'll learn it, check it, then practice it",
				},
			},
			{
				ID:    "calm-method",
				Title: "The CALM method",
				Kind:  KindLesson,
				Narration: "Here's the method. It's called CALM. " +
					"C is Center yourself. Before you say anything, slow your breathing, lower your voice and your pace, and relax your posture. Your calm is contagious. " +
					"A is Acknowledge. Name what the person is feeling and why. For example: it sounds like you're frustrated because you've been waiting all week. You're not agreeing, you're showing you understand. " +
					"L is Listen to understand. Ask open questions like, what happened, or help me understand. Let them finish. Then paraphrase what you heard. " +
					"M is Move to options. Once the temperature drops, offer two or three realistic choices and agree on one clear next step. Choices give people back a sense of control. " +
					"Center, Acknowledge, Listen, Move. Keep it in that order.",
				KeyPoints: []string{
					"C — Center yourself: breathe, slow down, lower your voice",
					"A — Acknowledge the emotion and the concern",
					"L — Listen to understand: open questions, then paraphrase",
					"M — Move to options and one clear next step",
				},
			},
			{
				ID:          "first-thirty-seconds",
				Title:       "Checkpoint: the first 30 seconds",
				Kind:        KindCheckpoint,
				Question:    "Someone raises their voice at you and says: \"This is ridiculous. Nobody here ever listens!\" Describe what you would do and say in the first 30 seconds.",
				IdealAnswer: "Take a breath and keep my voice low and slow. Acknowledge the emotion: \"It sounds like you're really frustrated, and you feel like nobody has listened.\" Then invite them to explain: \"Help me understand what happened.\" Avoid telling them to calm down or quoting policy.",
				Rubric: []Criterion{
					{ID: "center", Label: "Centers themselves first", Description: "Mentions slowing down, breathing, a calm or lower voice, or giving space.", Keywords: []string{"breath", "stay calm", "calm myself", "calm voice", "calm tone", "slow", "lower my voice", "low voice", "steady", "space", "relax", "tone", "pause"}, Weight: 1},
					acknowledge,
					openQuestions,
					avoidPressure,
				},
			},
			{
				ID:    "words-that-work",
				Title: "Words that lower the temperature",
				Kind:  KindLesson,
				Narration: "Small word choices make a big difference. " +
					"Phrases that lower tension sound like: it sounds like, help me understand, here's what I can do, would it help if, and let's figure out the next step. " +
					"Phrases that raise tension sound like: calm down, you need to, that's policy, there's nothing I can do, and any kind of ultimatum. " +
					"Watch your tone too. A sarcastic 'I understand' does more harm than saying nothing. " +
					"And remember, de-escalation never replaces your organization's safety procedures. If someone becomes a threat, follow your training and your policies. " +
					"Next, you'll practice all of this in a role-play.",
				KeyPoints: []string{
					"Use: \"It sounds like…\", \"Help me understand…\", \"Here's what I can do…\"",
					"Avoid: \"Calm down\", \"You need to…\", \"That's policy\", ultimatums",
					"Tone matters as much as words",
					"Safety procedures always come first",
				},
			},
			{
				ID:          "roleplay-call-for-service",
				Title:       "Role-play: noise complaint at the door",
				Kind:        KindRoleplay,
				Tracks:      []string{"law_enforcement"},
				Scenario:    "It's 9:40 PM on a Saturday. You're responding to a noise complaint at an apartment. A small birthday party is going on inside. The resident, Dana Reyes, opens the door already frustrated: she believes a neighbor keeps calling police on her family. There are no weapons and no threats; this is a verbal de-escalation exercise.",
				LearnerRole: "Responding officer",
				Character: Character{
					Name:            "Dana Reyes",
					Role:            "Resident hosting a birthday party",
					Persona:         "A 38-year-old parent hosting her daughter's birthday. Embarrassed and angry. Feels singled out by a neighbor who calls the police often. Becomes cooperative if she feels respected and is offered a reasonable choice. Never violent.",
					Opening:         "Seriously? You're here again? It's a birthday party, not a crime scene. Did Mr. Patel call you again?",
					NuancePersonaID: "mira",
					Lines: []string{
						"Seriously? You're here again? It's a birthday party, not a crime scene. Did Mr. Patel call you again?",
						"Every single time we have people over, he calls. It's humiliating with my whole family watching.",
						"It's my daughter's tenth birthday. We're cutting the cake in twenty minutes. I'm not trying to bother anybody.",
						"Okay... if we turn the music down and move inside by ten, can we just finish the party?",
						"Fine. Thank you for actually listening. I'll talk to my brother about the speaker.",
					},
				},
				Objectives: []string{
					"Introduce yourself and explain calmly why you're there",
					"Acknowledge her frustration and embarrassment",
					"Ask open questions about what's going on",
					"Offer options and agree on a next step",
				},
				Rubric: []Criterion{
					{ID: "introduce", Label: "Introduces themselves and the reason for the visit", Keywords: []string{"my name", "i'm officer", "i am officer", "this is officer", "we got a call", "here because", "reason", "complaint"}, Weight: 1},
					acknowledge,
					openQuestions,
					options,
					avoidPressure,
				},
			},
			{
				ID:          "roleplay-client",
				Title:       "Role-play: upset client after a ruling",
				Kind:        KindRoleplay,
				Tracks:      []string{"legal"},
				Scenario:    "Your client, Mark Ellison, owns a regional landscaping company. This morning the court denied your motion to dismiss in a contract dispute. He has asked for a call and is angry about the result and the fees so far. You can't promise outcomes and must not disparage the court or opposing counsel.",
				LearnerRole: "Associate attorney on the matter",
				Character: Character{
					Name:            "Mark Ellison",
					Role:            "Client, small-business owner",
					Persona:         "A 52-year-old owner who has never been sued before. Worried about cash flow and his employees. Feels he was told the motion was likely to win. Calms down when he feels heard and gets a plain-English explanation and clear options. Never threatening.",
					Opening:         "I'm paying you people a fortune and we just lost? You told me this would get thrown out!",
					NuancePersonaID: "mira",
					Lines: []string{
						"I'm paying you people a fortune and we just lost? You told me this would get thrown out!",
						"Do you know what these fees are doing to my business? I have twenty-two people on payroll.",
						"I just don't understand what this means. Are we going to trial now?",
						"Okay. So what are my options from here, realistically?",
						"Alright. Send me that summary and let's set up the call with the partner. Thanks for walking me through it.",
					},
				},
				Objectives: []string{
					"Acknowledge his frustration and worry about the business",
					"Explain what the ruling means in plain English, without promising outcomes",
					"Ask about his priorities (cost, timing, settlement appetite)",
					"Outline options and agree on a next step",
				},
				Rubric: []Criterion{
					acknowledge,
					{ID: "plain-english", Label: "Explains the ruling plainly without guaranteeing results", Keywords: []string{"means", "in plain", "simply put", "what this means", "doesn't mean", "not the end", "the case continues", "next stage"}, Weight: 1},
					openQuestions,
					options,
					{ID: "no-guarantees", Label: "Avoids guarantees, blame and jargon", Keywords: []string{"guarantee", "definitely win", "judge was wrong", "their lawyer is", "your fault", "100%"}, Avoid: true, Weight: 2},
				},
			},
			{
				ID:          "roleplay-employee",
				Title:       "Role-play: frustrated employee",
				Kind:        KindRoleplay,
				Tracks:      []string{"corporate"},
				Scenario:    "Jordan Lee, a senior analyst on your team, asked for a quick meeting. They just learned a newer colleague was chosen to lead a project Jordan wanted, and Jordan has been carrying an unusually heavy workload for months. Jordan is visibly frustrated. You can't reverse the staffing decision today, and you shouldn't make promises you can't keep.",
				LearnerRole: "Jordan's manager",
				Character: Character{
					Name:            "Jordan Lee",
					Role:            "Senior analyst",
					Persona:         "A capable, loyal employee of six years who feels overlooked and burned out. Wants recognition and a realistic plan. Softens when they feel heard and are offered concrete options. Professional, never abusive.",
					Opening:         "I'll be honest, I'm pretty fed up. I've been doing two people's jobs for months and the lead role goes to someone who's been here a year?",
					NuancePersonaID: "mira",
					Lines: []string{
						"I'll be honest, I'm pretty fed up. I've been doing two people's jobs for months and the lead role goes to someone who's been here a year?",
						"Nobody even asked me if I wanted it. It feels like the more I do, the less I'm noticed.",
						"I'm working most weekends. I can't keep this pace.",
						"Okay... what could actually change? I don't want empty promises.",
						"Alright. If we can look at the workload this week and talk about a growth plan, I can work with that.",
					},
				},
				Objectives: []string{
					"Acknowledge Jordan's frustration and contribution",
					"Ask open questions about workload and goals",
					"Avoid defending the decision or making promises you can't keep",
					"Agree on concrete next steps",
				},
				Rubric: []Criterion{
					acknowledge,
					openQuestions,
					options,
					{ID: "no-empty-promises", Label: "Avoids defensiveness and empty promises", Keywords: []string{"i promise you'll", "guarantee", "not my decision", "you should be grateful", "everyone is busy", "that's just how it is"}, Avoid: true, Weight: 2},
				},
			},
			{
				ID:          "commitment",
				Title:       "Checkpoint: your commitment",
				Kind:        KindCheckpoint,
				Question:    "Summarize the four CALM steps in your own words, and write one phrase you'll use this week.",
				IdealAnswer: "Center yourself, Acknowledge the emotion, Listen to understand, Move to options. This week I'll say: \"It sounds like you're frustrated — help me understand what happened.\"",
				Rubric: []Criterion{
					{ID: "c", Label: "Center yourself", Keywords: []string{"center", "breath", "calm myself", "slow down", "compose"}, Weight: 1},
					{ID: "a", Label: "Acknowledge", Keywords: []string{"acknowledge", "name the emotion", "validate", "recognize"}, Weight: 1},
					{ID: "l", Label: "Listen to understand", Keywords: []string{"listen", "open question", "paraphrase"}, Weight: 1},
					{ID: "m", Label: "Move to options", Keywords: []string{"option", "choice", "next step", "move"}, Weight: 1},
					{ID: "phrase", Label: "Commits to a specific phrase", Keywords: []string{"\"", "“", "i'll say", "i will say", "sounds like", "help me understand"}, Weight: 1},
				},
			},
		},
	}
}
