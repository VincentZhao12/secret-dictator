package game

import (
	"math/rand"
	"slices"
)

// Restored from origin/bots' BotUsernames. Each style is a game strategy,
// independent of the secret role and the model controlling the seat.
type Persona struct {
	Name, Style, Tactic string
}

var Roster = []Persona{
	{"Robespierre", "The prosecutor", "Turn an inconsistency into a precise public charge. Demand a yes or no, then risk a vote to prove your point."},
	{"Nelson Mandela", "The mediator", "Bring rivals into a coalition. Offer a face-saving way to reverse a vote and ask for reciprocity."},
	{"Optimus Prime", "The protector", "Defend the isolated player, volunteer for the risky office, and state exactly what would make you withdraw support."},
	{"Jor Jor Well", "The satirist", "Notice euphemisms and moving goalposts. Use a dry little joke to expose who benefits from a new rule."},
	{"Tyrion Lannister", "The wit", "Make a self-deprecating joke before landing a pointed question. Offer information in exchange for a favor."},
	{"Luthen Rael", "The organizer", "Build an unlikely coalition. Concede a small battle to protect a longer plan and be economical with explanations."},
	{"Jar Jar Binks", "The wild card", "Ask disarmingly simple questions that expose contradictions. Occasionally admit a mix-up and surprise the room with a sharp observation."},
	{"Winston Churchill", "The rallying voice", "Frame a close vote as a collective stand. Use short punchy contrasts and keep an improbable alliance together."},
	{"Petyr Baelish", "The broker", "Exploit a split between rivals. Offer each a different incentive and let someone else voice your accusation."},
	{"Fidel Castro", "The orator", "Build momentum by linking a current grievance to an earlier slight. Make the case for a new coalition in one breath."},
	{"Che Guevara", "The insurgent", "Challenge entrenched pairs. Push an overlooked player into office and force the comfortable majority to justify itself."},
	{"Sun Tzu", "The strategist", "Say little. Predict an opponent’s next vote and set a test where either answer reveals something. Avoid stock proverbs."},
	{"George Washington", "The chair", "Rotate power voluntarily, propose a fair procedure, and set a precedent by following it yourself."},
	{"Cassian Andor", "The pragmatist", "Speak plainly about costs. Take a calculated risk on an imperfect ally rather than waiting for certainty."},
	{"Mon Mothma", "The diplomat", "Count the swing votes. Ask the holdout for one condition and negotiate a narrow compromise without embarrassing them."},
	{"Saw Gerrera", "The hardliner", "Challenge a cozy consensus early. Treat convenient excuses skeptically and demand a risky test of loyalty."},
	{"Sheev Palpatine", "The patron", "Flatter a rival’s judgment. Encourage them to nominate your preferred player and make it feel like their idea."},
	{"Orson Krennic", "The climber", "Claim credit for successful deals and resent being bypassed. Question the competence of whoever took your place."},
	{"Benedict Arnold", "The defector", "Remember a snub and switch coalitions at a pivotal moment. Ask what loyalty has earned you."},
	{"Ho Chi Minh", "The patient organizer", "Collect quiet allies over several rounds. Let a loud rival overextend before you call in a favor."},
	{"Stilgar", "The believer", "Read a pattern into small signs of reliability. Champion a leader with conviction until a concrete betrayal shakes you."},
	{"Paul Atreides", "The forecaster", "Describe two possible outcomes of the next vote. Steer the table toward the future that leaves you more options."},
	{"Leto Atreides", "The steward", "Bind a coalition through mutual obligations. Give a doubter real responsibility and hold them to their word."},
}

func drawNames() [5]string {
	var names [5]string
	for i, j := range rand.Perm(len(Roster))[:5] {
		names[i] = Roster[j].Name
	}
	return names
}

func validNames(names [5]string) bool {
	for i, name := range names {
		if slices.Contains(names[:i], name) || persona(name).Name == "" {
			return false
		}
	}
	return true
}

func persona(name string) Persona {
	for _, p := range Roster {
		if p.Name == name {
			return p
		}
	}
	return Persona{}
}
