package desktop

// Denetim kimlikleri. 1 ve 2 Windows'ta Enter ve Esc için ayrılmıştır.
const (
	idTabs = 100 + iota
	idStatus

	idRecord
	idRecordCancel
	idTranslate
	idHint
	idPreviewLabel
	idPreview
	idCopy
	idSaveText

	idTextLabel
	idText
	idSpeakLangLabel
	idSpeakLang
	idSpeakVoiceLabel
	idSpeakVoice
	idSpeak
	idSpeakCancel
	idPlay
	idSaveAudio

	idSoundKeepLabel
	idSoundKeep
	idSoundKeepSave
	idSoundInfo
	idSoundList
	idSoundPlay
	idSoundStop
	idSoundSave
	idSoundDelete
	idSoundDeleteAll

	idVoiceListLabel
	idVoiceList
	idVoicePlay
	idVoiceRename
	idVoiceRemove
	idVoiceNameLabel
	idVoiceName
	idVoiceLangLabel
	idVoiceLang
	idVoiceFile
	idVoiceRecord
	idVoiceFileName
	idConsent
	idVoiceAdd

	idWordsHint
	idWordsLabel
	idWords
	idWordsSave
	idWordsReload
	idWordsPath

	idModelListLabel
	idModelList
	idModelInfo
	idInstallState
	idInstall
	idInstallCancel
	idInstallNote

	idLangLabel
	idLang
	idModelLabel
	idModel
	idMicLabel
	idMic
	idThreadsLabel
	idThreads
	idDeviceLabel
	idDevice
	idHotkeyLabel
	idHotkey
	idModeLabel
	idMode
	idUILabel
	idUI
	idAutoPaste
	idAutoPasteHint
	idAutostart
	idSaveSettings
	idCheck
	idResetSettings
	idLogo

	idLabHint
	idLab
	idLabReload
)

const (
	pageAll = iota - 1
	pageDictate
	pageSpeak
	pageSounds
	pageVoices
	pageWords
	pageModels
	pageSettings
	pageLab
	pageCount
)

// Pencerenin 96 DPI'daki en küçük iç boyutu.
const minWidth, minHeight = 600, 462

type rect struct{ x, y, w, h int }

// layout denetimlerin yerini 96 DPI birimiyle hesaplar; ekran ölçeği sonra uygulanır.
func layout(w, h int) map[int]rect {
	w, h = max(w, minWidth), max(h, minHeight)
	const m, top, label = 12, 48, 170
	cw := w - 2*m
	statusY := h - m - 56
	bottom := statusY - 8
	row := bottom - 30 // alttaki düğme satırı
	r := map[int]rect{
		idTabs:   {m, 8, cw, 30},
		idStatus: {m, statusY, cw, 56},

		idRecord:       {m, top, 260, 36},
		idRecordCancel: {m + 268, top, 120, 36},
		idTranslate:    {m + 396, top, cw - 396, 36},
		idHint:         {m, top + 42, cw, 40}, // iki satır
		idPreviewLabel: {m, top + 84, cw, 20},
		idPreview:      {m, top + 106, cw, row - 8 - (top + 106)},
		idCopy:         {m, row, 150, 30},
		idSaveText:     {m + 158, row, 200, 30},

		idTextLabel:       {m, top, cw, 20},
		idText:            {m, top + 22, cw, row - 42 - (top + 22)},
		idSpeakLangLabel:  {m, row - 30, 70, 20},
		idSpeakLang:       {m + 74, row - 34, 150, 26},
		idSpeakVoiceLabel: {m + 240, row - 30, 50, 20},
		idSpeakVoice:      {m + 294, row - 34, cw - 294, 26},
		idSpeak:           {m, row, 130, 30},
		idSpeakCancel:     {m + 138, row, 100, 30},
		idPlay:            {m + 246, row, 130, 30},
		idSaveAudio:       {m + 384, row, 180, 30},
	}

	r[idSoundKeepLabel] = rect{m, top + 5, 190, 20}
	r[idSoundKeep] = rect{m + 194, top + 1, 130, 26}
	r[idSoundKeepSave] = rect{m + 332, top, 150, 30}
	r[idSoundInfo] = rect{m, top + 38, cw, 40} // iki satır
	r[idSoundList] = rect{m, top + 80, cw, row - 8 - (top + 80)}
	r[idSoundPlay] = rect{m, row, 80, 30}
	r[idSoundStop] = rect{m + 86, row, 80, 30}
	r[idSoundSave] = rect{m + 172, row, 130, 30}
	r[idSoundDelete] = rect{m + 308, row, 134, 30}
	r[idSoundDeleteAll] = rect{m + 448, row, 128, 30}

	add := row // yeni profil bölümü aşağıya yaslanır, liste büyür
	r[idVoiceListLabel] = rect{m, top, 300, 20}
	r[idVoiceList] = rect{m, top + 22, cw - 170, add - 154 - (top + 22)}
	r[idVoicePlay] = rect{w - m - 160, top + 22, 160, 30}
	r[idVoiceRename] = rect{w - m - 160, top + 56, 160, 30}
	r[idVoiceRemove] = rect{w - m - 160, top + 90, 160, 30}
	r[idVoiceNameLabel] = rect{m, add - 142, 90, 20}
	r[idVoiceName] = rect{m + 94, add - 146, 220, 26}
	r[idVoiceLangLabel] = rect{m + 330, add - 142, 74, 20}
	r[idVoiceLang] = rect{m + 408, add - 146, 150, 26}
	r[idVoiceFile] = rect{m, add - 110, 170, 30}
	r[idVoiceRecord] = rect{m + 178, add - 110, 170, 30}
	r[idVoiceFileName] = rect{m + 358, add - 104, cw - 358, 20}
	r[idConsent] = rect{m, add - 72, cw, 62}
	r[idVoiceAdd] = rect{m, row, 180, 30}

	r[idWordsHint] = rect{m, top, cw, 84}
	r[idWordsLabel] = rect{m, top + 90, cw, 20}
	r[idWords] = rect{m, top + 112, cw, row - 32 - (top + 112)}
	r[idWordsPath] = rect{m, row - 26, cw, 20}
	r[idWordsSave] = rect{m, row, 180, 30}
	r[idWordsReload] = rect{m + 188, row, 200, 30}

	r[idModelListLabel] = rect{m, top, 250, 20}
	r[idModelList] = rect{m, top + 22, 250, row - 36 - (top + 22)}
	r[idModelInfo] = rect{m + 262, top + 22, cw - 262, row - 36 - (top + 22)}
	r[idInstallState] = rect{m, row - 28, cw, 20}
	r[idInstall] = rect{m, row, 180, 30}
	r[idInstallCancel] = rect{m + 188, row, 150, 30}
	r[idInstallNote] = rect{m + 350, row + 5, cw - 350, 20}

	for i, p := range [][2]int{{idLangLabel, idLang}, {idModelLabel, idModel}, {idMicLabel, idMic}, {idThreadsLabel, idThreads},
		{idDeviceLabel, idDevice}, {idHotkeyLabel, idHotkey}, {idModeLabel, idMode}, {idUILabel, idUI}} {
		y := top + i*28
		r[p[0]] = rect{m, y + 4, label, 20}
		r[p[1]] = rect{m + label + 8, y, 260, 26}
	}
	mic := r[idMic]
	mic.w = cw - label - 8 // aygıt adları uzundur
	r[idMic] = mic
	r[idLogo] = rect{m + label + 276, top + 4*28, 130, 40} // seçimlerin sağındaki boşluk
	r[idAutoPaste] = rect{m, top + 228, cw, 24}
	r[idAutoPasteHint] = rect{m + 18, top + 252, cw - 18, 20}
	r[idAutostart] = rect{m, top + 276, cw, 24}
	r[idSaveSettings] = rect{m, row, 180, 30}
	r[idCheck] = rect{m + 188, row, 210, 30}
	r[idResetSettings] = rect{m + 406, row, 170, 30}

	r[idLabHint] = rect{m, top, cw, 40}
	r[idLab] = rect{m, top + 44, cw, row - 8 - (top + 44)}
	r[idLabReload] = rect{m, row, 180, 30}
	return r
}
