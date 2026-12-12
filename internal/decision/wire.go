package decision

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
)

type apiRequest struct {
	Model     string        `json:"model"`
	Input     any           `json:"input"`
	Questions []apiQuestion `json:"questions"`
}

type apiQuestion struct {
	Type         string      `json:"type"`
	Name         string      `json:"name,omitempty"`
	Instructions string      `json:"instructions"`
	Choices      []apiChoice `json:"choices,omitempty"`
	Levels       []apiLevel  `json:"levels,omitempty"`
}

type apiChoice struct {
	Value string `json:"value"`
}

type apiLevel struct {
	Label string `json:"label"`
}

type inputMessage struct {
	Type    string      `json:"type"`
	Role    string      `json:"role"`
	Content []inputPart `json:"content"`
}

type inputPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL string          `json:"image_url,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
}

func encodeRequest(input Input, questions []Question) ([]byte, error) {
	if len(questions) < 1 || len(questions) > 400 {
		return nil, errors.New("質問は 1〜400 件を指定してください")
	}
	request := apiRequest{Model: model, Input: input.Text, Questions: make([]apiQuestion, len(questions))}
	for i, question := range questions {
		item, err := encodeQuestion(question)
		if err != nil {
			return nil, fmt.Errorf("質問 %d の形式が無効です。%w", i+1, err)
		}
		request.Questions[i] = item
	}
	if len(input.JSON) > 0 || len(input.Images) > 0 {
		message, err := richInput(input)
		if err != nil {
			return nil, err
		}
		request.Input = []inputMessage{message}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, errors.New("Decision API の入力を JSON に変換できません")
	}
	return body, nil
}

func encodeQuestion(question Question) (apiQuestion, error) {
	item := apiQuestion{Type: question.Type, Name: question.Name, Instructions: question.Instructions}
	switch question.Type {
	case "predicate":
	case "choice":
		if len(question.Choices) < 2 || len(question.Choices) > 255 {
			return apiQuestion{}, errors.New("選択肢は 2〜255 件を指定してください")
		}
		seen := make(map[string]bool, len(question.Choices))
		for _, value := range question.Choices {
			if seen[value] {
				return apiQuestion{}, errors.New("選択肢が重複しています")
			}
			seen[value] = true
			item.Choices = append(item.Choices, apiChoice{Value: value})
		}
	case "score":
		if len(question.Levels) < 2 || len(question.Levels) > 10 {
			return apiQuestion{}, errors.New("評価段階は 2〜10 件を指定してください")
		}
		for _, label := range question.Levels {
			item.Levels = append(item.Levels, apiLevel{Label: label})
		}
	default:
		return apiQuestion{}, errors.New("未対応の質問形式です")
	}
	return item, nil
}

func richInput(input Input) (inputMessage, error) {
	message := inputMessage{Type: "message", Role: "user"}
	if input.Text != "" {
		message.Content = append(message.Content, inputPart{Type: "input_text", Text: input.Text})
	}
	if len(input.JSON) > 0 {
		data, err := compactInputJSON(input.JSON)
		if err != nil {
			return inputMessage{}, err
		}
		message.Content = append(message.Content, inputPart{Type: "input_json", Data: data})
	}
	for i, data := range input.Images {
		mediaType := http.DetectContentType(data)
		if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, mediaType) {
			return inputMessage{}, fmt.Errorf("画像 %d の形式に対応していません", i+1)
		}
		imageURL := "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(data)
		message.Content = append(message.Content, inputPart{Type: "input_image", ImageURL: imageURL})
	}
	return message, nil
}

func compactInputJSON(raw json.RawMessage) (json.RawMessage, error) {
	errShape := errors.New("JSON 入力にはオブジェクトまたはオブジェクトの配列を指定してください")
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, errShape
	}
	data := compact.Bytes()
	if len(data) > 256<<10 {
		return nil, errors.New("JSON 入力は 256 KiB 以下にしてください")
	}
	switch data[0] {
	case '{':
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, errShape
		}
		for _, item := range items {
			if item[0] != '{' {
				return nil, errShape
			}
		}
	default:
		return nil, errShape
	}
	return data, nil
}

type apiAnswer struct {
	Name          string      `json:"name"`
	Type          string      `json:"type"`
	Probability   *float64    `json:"probability"`
	Choice        *string     `json:"choice"`
	Confidence    *float64    `json:"confidence"`
	Score         *float64    `json:"score"`
	Probabilities []apiOption `json:"probabilities"`
}

type apiOption struct {
	Value       json.RawMessage `json:"value"`
	Label       *string         `json:"label"`
	Probability *float64        `json:"probability"`
}

func decodeResult(body []byte, questions []Question) (Result, error) {
	var reply struct {
		Answers []apiAnswer `json:"answers"`
		Usage   struct {
			InputTokens int `json:"input_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &reply); err != nil || len(reply.Answers) != len(questions) {
		return Result{}, errors.New("Decision API の応答形式が無効です")
	}
	result := Result{Answers: make([]Answer, len(questions)), InputTokens: reply.Usage.InputTokens}
	for i, item := range reply.Answers {
		answer, ok := decodeAnswer(item, questions[i])
		if !ok {
			return Result{}, fmt.Errorf("Decision API の回答 %d の形式が無効です", i+1)
		}
		result.Answers[i] = answer
	}
	return result, nil
}

func decodeAnswer(item apiAnswer, question Question) (Answer, bool) {
	answer := Answer{Name: item.Name, Type: item.Type}
	if item.Name != question.Name || (item.Type != question.Type && item.Type != "refusal") {
		return Answer{}, false
	}
	switch item.Type {
	case "refusal":
		return answer, true
	case "predicate":
		if !validProbability(item.Probability) {
			return Answer{}, false
		}
		answer.Probability = *item.Probability
		return answer, true
	case "choice":
		if item.Choice == nil || !slices.Contains(question.Choices, *item.Choice) {
			return Answer{}, false
		}
		answer.Choice = *item.Choice
	case "score":
		if item.Score == nil {
			return Answer{}, false
		}
		answer.Score = *item.Score
	}
	if !validProbability(item.Confidence) || item.Probabilities == nil {
		return Answer{}, false
	}
	answer.Confidence = *item.Confidence
	answer.Probabilities = make([]Option, len(item.Probabilities))
	for i, option := range item.Probabilities {
		if !validProbability(option.Probability) {
			return Answer{}, false
		}
		var value *string
		if item.Type == "choice" {
			if err := json.Unmarshal(option.Value, &value); err != nil || value == nil || !slices.Contains(question.Choices, *value) {
				return Answer{}, false
			}
		} else {
			value = option.Label
			if value == nil {
				return Answer{}, false
			}
		}
		answer.Probabilities[i] = Option{Value: *value, Probability: *option.Probability}
	}
	return answer, true
}

func validProbability(value *float64) bool {
	return value != nil && *value >= 0 && *value <= 1
}
