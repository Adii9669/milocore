package messages

import "testing"

func TestChatPollValidatesOptionsAndVotes(t *testing.T) {
	raw := chatPollPrefix + `{"question":"Lunch?","options":["Pizza","Soup"],"hours":24,"multiple":false}`
	poll, ok := parseChatPoll(raw)
	if !ok || !poll.validVote([]int{1}) || !poll.validVote([]int{}) ||
		poll.validVote([]int{0, 1}) || poll.validVote([]int{2}) {
		t.Fatal("single-answer poll did not enforce its choices")
	}
	poll.Multiple = true
	if !poll.validVote([]int{0, 1}) || poll.validVote([]int{0, 0}) || poll.validVote([]int{-1}) {
		t.Fatal("multiple-answer poll did not enforce distinct in-range choices")
	}
	for _, invalid := range []string{
		`{"question":"Lunch?","options":["Pizza"," pizza "],"hours":24}`,
		`{"question":"Lunch?","options":["Pizza","Soup"],"hours":0}`,
		`{"question":"Lunch?","options":["Pizza"],"hours":24}`,
	} {
		if _, ok := parseChatPoll(chatPollPrefix + invalid); ok {
			t.Fatalf("accepted invalid poll %s", invalid)
		}
	}
}
