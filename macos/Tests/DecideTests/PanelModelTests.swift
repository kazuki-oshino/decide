@testable import Decide
import DecideCore
import Foundation
import Testing

@Test @MainActor func previewAndQuestionsDetermineSubmitAvailability() {
    let panel = PanelModel()
    #expect(!panel.canSend)
    panel.replace(with: .text("   \n"))
    #expect(!panel.canSend)
    panel.replace(with: .text("Example"))
    #expect(panel.canSend)
    panel.preset = .custom
    #expect(!panel.canSend)
    panel.question = "Is this in English?"
    #expect(panel.canSend)
    #expect(panel.rules.map(\.question) == ["Is this in English?"])
    panel.phase = .sending
    #expect(!panel.canSend)
    panel.phase = .result([])
    panel.question = "Is this in Japanese?"
    guard case .draft = panel.phase else {
        Issue.record("質問を修正したときに古い判定が残っています")
        return
    }
}

@Test @MainActor func imageAndTextDoNotShareHiddenInput() {
    let panel = PanelModel()
    panel.replace(with: .text("Only text"))
    panel.replace(with: .image(Data([0x01])))
    #expect(panel.text.isEmpty)
    #expect(panel.canSend)
    #expect(panel.preset == .screenshot)
    panel.replace(with: .text("Only more text"))
    #expect(panel.image == nil)
    #expect(panel.preset == .writing)
    panel.preset = .custom
    panel.question = "Question"
    panel.clear()
    #expect(panel.text.isEmpty)
    #expect(panel.question.isEmpty)
    #expect(!panel.canSend)
}

@Test @MainActor func checksProduceNamedQuestions() {
    for preset in [Preset.writing, .english, .code, .screenshot] {
        let rules = preset.rules(question: "")
        #expect(rules.count > 1)
        #expect(Set(rules.map(\.name)).count == rules.count)
        #expect(rules.allSatisfy { !$0.question.isEmpty })
    }
}
