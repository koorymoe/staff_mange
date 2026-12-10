package handler

// ═══ 🏗️ مركز القيادة ← العقود والمستخلصات والضمانات — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

func (h *PmHandler) Parties(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Parties()
	if err != nil {
		pmFail(w, "pm.parties", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddParty(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPartyInput](w, r); ok {
		id, err := h.svc.AddParty(pmMe(r), in)
		pmCreated(w, "pm.party.add", id, err)
	}
}

func (h *PmHandler) UpdateParty(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPartyInput](w, r); ok {
		pmDone(w, "pm.party.update", h.svc.UpdateParty(r.PathValue("id"), in))
	}
}

func (h *PmHandler) ArchiveParty(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.party.archive", h.svc.ArchiveParty(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddSubcontract(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSubcontractInput](w, r); ok {
		id, err := h.svc.AddSubcontract(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.subcontract.add", id, err)
	}
}

func (h *PmHandler) UpdateSubcontract(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSubcontractInput](w, r); ok {
		pmDone(w, "pm.subcontract.update", h.svc.UpdateSubcontract(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ArchiveSubcontract(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.subcontract.archive", h.svc.ArchiveSubcontract(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) ReleaseRetention(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.subcontract.release", h.svc.ReleaseRetention(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) PreviewCertificate(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmCertInput](w, r); ok {
		out, err := h.svc.PreviewCertificate(r.PathValue("id"), in)
		if err != nil {
			pmFail(w, "pm.certificate.preview", err)
			return
		}
		WriteJSON(w, http.StatusOK, out)
	}
}

func (h *PmHandler) AddCertificate(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmCertInput](w, r); ok {
		id, err := h.svc.AddCertificate(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.certificate.add", id, err)
	}
}

func (h *PmHandler) ApproveCertificate(w http.ResponseWriter, r *http.Request) {
	if _, ok := pmDecode[struct{}](w, r); ok {
		owner := middleware.RoleFromContext(r) == "OWNER"
		pmDone(w, "pm.certificate.approve", h.svc.ApproveCertificate(pmMe(r), owner, r.PathValue("id")))
	}
}

func (h *PmHandler) PayCertificate(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Amount float64 `json:"amount"`
	}](w, r)
	if ok {
		pmDone(w, "pm.certificate.pay", h.svc.PayCertificate(pmMe(r), r.PathValue("id"), in.Amount))
	}
}

func (h *PmHandler) VoidCertificate(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.certificate.void", h.svc.VoidCertificate(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddBond(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmBondInput](w, r); ok {
		id, err := h.svc.AddBond(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.bond.add", id, err)
	}
}

func (h *PmHandler) UpdateBond(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmBondInput](w, r); ok {
		pmDone(w, "pm.bond.update", h.svc.UpdateBond(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ReleaseBond(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.bond.release", h.svc.ReleaseBond(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
