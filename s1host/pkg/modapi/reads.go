// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import (
	"encoding/binary"
	"fmt"

	"rimworld-go/internal/application/game/behavior"
	"rimworld-go/internal/application/game/tradeview"
	"rimworld-go/internal/domain/pawn/health"
)

// The read projections of the native world: value-only facts a provider reads
// through an optional ReadView domain reader or ReadView.Probe() on demand.
// They carry no policy; what to do with them stays with the module.
type MapWork = behavior.MapWork
type WorkDemand = behavior.WorkDemand
type ResidentWork = behavior.ResidentWork
type NativeMapWork = behavior.NativeMapWork
type Area = behavior.Area
type GrowZone = behavior.GrowZone
type Plant = behavior.Plant
type TroughContents = behavior.TroughContents
type Expeditions = behavior.Expeditions
type Caravan = behavior.Caravan
type CaravanCargo = behavior.CaravanCargo
type Settlement = behavior.Settlement
type SiteMap = behavior.SiteMap
type MapRequest = behavior.MapRequest
type Quest = behavior.Quest
type QuestPart = behavior.QuestPart
type QuestLine = behavior.QuestLine
type QuestReward = behavior.QuestReward
type ExpeditionLetter = behavior.Letter
type RouteEstimate = behavior.RouteEstimate

type HaulRead = behavior.HaulRead
type HaulStack = behavior.HaulStack
type HaulStorage = behavior.HaulStorage
type HaulCell = behavior.HaulCell
type RaiderFact = behavior.RaiderFact
type PrisonDemand = behavior.PrisonDemand
type PrisonDuty = behavior.PrisonDuty
type CommsPreviewWitness = behavior.CommsPreviewWitness
type PrisonCaptureWitness = behavior.PrisonCaptureWitness
type PrisonCurrentFacts = behavior.PrisonCurrentFacts
type CurrentSocialProbe = behavior.CurrentSocialProbe
type GuestCareWitness = behavior.GuestCareWitness
type CurrentGuestCareProbe = behavior.CurrentGuestCareProbe
type VisitGroup = behavior.VisitGroup
type VisitMember = behavior.VisitMember
type VisitSkill = behavior.VisitSkill
type VisitRelation = behavior.VisitRelation

type PawnFacts = behavior.PawnFacts
type PawnOperationalFacts = behavior.PawnOperationalFacts
type PawnOperationalRead = behavior.PawnOperationalRead

// PawnBrief is the inexpensive native per-pawn gate, without a full pawn
// snapshot. A ReadView may expose it through the optional EntityReadView.
type PawnBrief = behavior.PawnBrief
type EntityReadView = behavior.EntityReadView
type PawnNeedsFacts = behavior.PawnNeedsFacts
type PawnJobFacts = behavior.PawnJobFacts
type PawnCell = behavior.PawnCell
type PawnEntityReservation = behavior.PawnEntityReservation
type PawnTileReservation = behavior.PawnTileReservation
type PawnReservationFact = behavior.PawnReservationFact
type PawnWorkFact = behavior.PawnWorkFact
type PawnScheduleFacts = behavior.PawnScheduleFacts
type PawnHealthFacts = behavior.PawnHealthFacts
type PawnSkillFact = behavior.PawnSkillFact
type PawnMissingPart = behavior.PawnMissingPart
type PawnCareFacts = behavior.PawnCareFacts
type PawnDietFacts = behavior.PawnDietFacts
type PawnPackFacts = behavior.PawnPackFacts
type PawnPackItem = behavior.PawnPackItem
type PawnOpinion = behavior.PawnOpinion
type PawnOpinionPair = behavior.PawnOpinionPair
type PawnSightWitness = behavior.PawnSightWitness
type PawnOpinionWitness = behavior.PawnOpinionWitness
type PawnOpinionsProbe = behavior.PawnOpinionsProbe
type PawnPathRequest = behavior.PawnPathRequest
type PawnPathWitness = behavior.PawnPathWitness
type PawnPathGuardClearance = behavior.PawnPathGuardClearance
type PawnPathsProbe = behavior.PawnPathsProbe
type ProspectivePawnPathsProbe = behavior.ProspectivePawnPathsProbe
type PawnInteraction = behavior.PawnInteraction

type PawnDrugFacts = behavior.PawnDrugFacts
type DrugEffect = behavior.DrugEffect

type RecipeInput = behavior.RecipeInput
type RecipeKind = behavior.RecipeKind
type RecipeProduct = behavior.RecipeProduct
type WeaponProfile = behavior.WeaponProfile
type ApparelProfile = behavior.ApparelProfile
type ItemCondition = behavior.ItemCondition
type WornApparel = behavior.WornApparel
type RefillDemand = behavior.RefillDemand
type RefillFuel = behavior.RefillFuel
type InventoryRow = behavior.InventoryRow
type AnimalTaming = behavior.AnimalTaming

type GatheringFacts = behavior.GatheringFacts
type GatheringAdmission = behavior.GatheringAdmission
type ActiveGathering = behavior.ActiveGathering

type FoodReserve = behavior.FoodReserve
type ForageCandidate = behavior.ForageCandidate

type MiningProjection = behavior.MiningProjection
type MiningCellProjection = behavior.MiningCellProjection
type MiningPawnAccess = behavior.MiningPawnAccess
type MiningOreYield = behavior.MiningOreYield
type MiningPawnOreYield = behavior.MiningPawnOreYield
type MiningMaterialDemand = behavior.MiningMaterialDemand
type MiningMaterialStock = behavior.MiningMaterialStock

type TradeOrderPair = behavior.TradeOrderPair
type TradeOrderReadiness = behavior.TradeOrderReadiness
type TradeOrderReadinessProbe = behavior.TradeOrderReadinessProbe
type TradeQuoteRequest = behavior.TradeQuoteRequest
type TradeQuoteResult = behavior.TradeQuoteResult
type TradeQuoteSelectionProbe = behavior.TradeQuoteSelectionProbe
type TradeCommsReadModel = behavior.TradeCommsReadModel
type TradeFacilityView = behavior.TradeFacilityView
type TradeStackView = behavior.TradeStackView
type TradeCountView = behavior.TradeCountView
type TradeInventoryView = behavior.TradeInventoryView
type TradeApparelView = behavior.TradeApparelView
type TradeStockLotView = behavior.TradeStockLotView
type TradeStockLineView = behavior.TradeStockLineView
type TradeStockView = behavior.TradeStockView
type OrbitalDeliveryView = behavior.OrbitalDeliveryView
type TradeDeliveryStack = behavior.TradeDeliveryStack
type TradeCaravanView = behavior.TradeCaravanView
type TradeRequestView = behavior.TradeRequestView
type TradeView = tradeview.Trade
type CommsView = tradeview.Comms
type OrbitalView = tradeview.Orbital

type Calendar = behavior.Calendar
type WorldPawn = behavior.WorldPawn

// ObservationQueryRequest is the transport scope for one bounded native read.
// The caller owns per-scope cursor advancement, not the query transport.
type ObservationQueryRequest struct {
	MapID  uint32
	Epoch  uint64
	Cursor uint64
	Reads  []FacetFamilies
	Budget uint32
}

const (
	ObservationQueryMaxBytes        = 1 << 20
	ObservationQueryMaxRows         = 128
	ObservationQueryReplyHeader     = 56
	observationQueryHeader          = 24
	observationQueryChannelHeader   = 44
	observationQueryReadHeader      = 16
	observationQueryVersion         = 3
	observationQueryProgressVersion = 4
	observationQueryFacet           = 78
	observationQueryRequestCBOR     = uint32(1 << 31)
	observationQueryReplyCBOR       = uint32(2)
	observationQueryReplyFlag       = uint32(4)
	observationQueryReplyMore       = uint32(8)
)

// IsObservationQueryRequest distinguishes FM01 from the original FC02 query.
func IsObservationQueryRequest(src []byte) bool {
	return len(src) >= observationQueryHeader+40 &&
		binary.LittleEndian.Uint32(src[4:8]) == observationQueryVersion &&
		binary.LittleEndian.Uint32(src[8:12]) == observationQueryFacet &&
		binary.LittleEndian.Uint32(src[20:24]) >= 40 &&
		string(src[24:28]) == "FC02" &&
		string(src[60:64]) == "FM01"
}

func observationQueryScopeSize(q ObservationQueryRequest) (int, error) {
	if q.Budget == 0 || q.Budget > ObservationQueryMaxTrustedRows || len(q.Reads) == 0 || len(q.Reads) > ObservationQueryMaxRows {
		return 0, fmt.Errorf("observation query: invalid budget or read count")
	}
	n := observationQueryHeader + observationQueryChannelHeader
	seen := make(map[FacetID]bool, len(q.Reads))
	for _, read := range q.Reads {
		if read.Facet == 0 || read.Families == 0 || seen[read.Facet] {
			return 0, fmt.Errorf("observation query: invalid or duplicate facet scope")
		}
		seen[read.Facet] = true
		if len(read.Selector) > ObservationQueryMaxBytes-n-observationQueryReadHeader {
			return 0, fmt.Errorf("observation query: scope exceeds buffer limit")
		}
		n += observationQueryReadHeader + len(read.Selector)
	}
	return n, nil
}

// EncodeObservationQueryRequest writes the FC02+FM01 channel into the existing
// query_batch buffer. Bytes beyond the returned request length are reply space.
func EncodeObservationQueryRequest(dst []byte, q ObservationQueryRequest) (int, error) {
	n, err := observationQueryScopeSize(q)
	if err != nil {
		return 0, err
	}
	if len(dst) < n || len(dst) > ObservationQueryMaxTrustedBytes {
		return 0, fmt.Errorf("observation query: request buffer capacity")
	}
	clear(dst[:n])
	le := binary.LittleEndian
	le.PutUint32(dst[0:4], q.MapID)
	le.PutUint32(dst[4:8], observationQueryVersion)
	le.PutUint32(dst[8:12], observationQueryFacet)
	le.PutUint32(dst[16:20], observationQueryRequestCBOR|q.Budget)
	le.PutUint32(dst[20:24], uint32(n-observationQueryHeader))
	copy(dst[24:28], "FC02")
	le.PutUint64(dst[28:36], q.Epoch)
	le.PutUint32(dst[40:44], q.MapID)
	le.PutUint64(dst[52:60], q.Cursor)
	copy(dst[60:64], "FM01")
	le.PutUint32(dst[64:68], uint32(len(q.Reads)))
	at := observationQueryHeader + observationQueryChannelHeader
	for _, read := range q.Reads {
		le.PutUint32(dst[at:at+4], read.Facet)
		le.PutUint64(dst[at+4:at+12], uint64(read.Families))
		le.PutUint32(dst[at+12:at+16], uint32(len(read.Selector)))
		copy(dst[at+16:], read.Selector)
		at += observationQueryReadHeader + len(read.Selector)
	}
	return n, nil
}

// DecodeObservationQueryRequest returns detached ordered Reads for both query
// paths. The source buffer may be overwritten after the call.
func DecodeObservationQueryRequest(src []byte) (ObservationQueryRequest, error) {
	if len(src) < observationQueryHeader+observationQueryChannelHeader ||
		len(src) > ObservationQueryMaxTrustedBytes || !IsObservationQueryRequest(src) {
		return ObservationQueryRequest{}, fmt.Errorf("observation query: invalid FM01 header")
	}
	le := binary.LittleEndian
	channelLen := le.Uint32(src[20:24])
	if channelLen < observationQueryChannelHeader ||
		uint64(channelLen) > uint64(len(src)-observationQueryHeader) {
		return ObservationQueryRequest{}, fmt.Errorf("observation query: invalid channel length")
	}
	if le.Uint32(src[12:16]) != 0 || le.Uint32(src[36:40]) != 0 ||
		le.Uint64(src[44:52]) != 0 || le.Uint32(src[0:4]) != le.Uint32(src[40:44]) {
		return ObservationQueryRequest{}, fmt.Errorf("observation query: invalid cursor header")
	}
	limit := le.Uint32(src[16:20])
	if limit&observationQueryRequestCBOR == 0 {
		return ObservationQueryRequest{}, fmt.Errorf("observation query: CBOR required")
	}
	q := ObservationQueryRequest{
		MapID:  le.Uint32(src[0:4]),
		Epoch:  le.Uint64(src[28:36]),
		Cursor: le.Uint64(src[52:60]),
		Budget: limit &^ observationQueryRequestCBOR,
	}
	count := le.Uint32(src[64:68])
	if count == 0 || count > ObservationQueryMaxRows {
		return ObservationQueryRequest{}, fmt.Errorf("observation query: invalid read count")
	}
	end := observationQueryHeader + int(channelLen)
	at := observationQueryHeader + observationQueryChannelHeader
	q.Reads = make([]FacetFamilies, 0, count)
	for range count {
		if end-at < observationQueryReadHeader {
			return ObservationQueryRequest{}, fmt.Errorf("observation query: truncated read")
		}
		n := le.Uint32(src[at+12 : at+16])
		if uint64(n) > uint64(end-at-observationQueryReadHeader) {
			return ObservationQueryRequest{}, fmt.Errorf("observation query: truncated selector")
		}
		read := FacetFamilies{
			Facet:    le.Uint32(src[at : at+4]),
			Families: FamilyMask(le.Uint64(src[at+4 : at+12])),
		}
		at += observationQueryReadHeader
		if n != 0 {
			read.Selector = append([]byte(nil), src[at:at+int(n)]...)
		}
		at += int(n)
		q.Reads = append(q.Reads, read)
	}
	if at != end {
		return ObservationQueryRequest{}, fmt.Errorf("observation query: trailing channel data")
	}
	if _, err := observationQueryScopeSize(q); err != nil {
		return ObservationQueryRequest{}, err
	}
	return q, nil
}

// ObservationQueryProgress is the transport receipt, not a second read.
type ObservationQueryProgress struct {
	MapID            uint32
	Epoch            uint64
	From             uint64
	To               uint64
	More             bool
	WorkUsed         uint32
	ReplyBytes       uint32
	FullOnlyFamilies FamilyMask
}

// EncodeObservationQueryReply writes a receipt and already encoded K1 bytes.
// The host encodes the native batch exactly once before calling this function.
func EncodeObservationQueryReply(dst []byte, p ObservationQueryProgress, batch []byte) (int, error) {
	if len(dst) < ObservationQueryReplyHeader ||
		len(dst) > ObservationQueryMaxTrustedBytes ||
		len(batch) > len(dst)-ObservationQueryReplyHeader || len(batch) == 0 {
		return 0, fmt.Errorf("observation query: reply exceeds buffer capacity")
	}
	if err := EncodeObservationQueryProgress(dst[:ObservationQueryReplyHeader], p); err != nil {
		return 0, err
	}
	copy(dst[ObservationQueryReplyHeader:], batch)
	return ObservationQueryReplyHeader + len(batch), nil
}

// EncodeObservationQueryProgress writes the fixed transport receipt. B uses
// this header alone; A appends the already encoded native batch.
func EncodeObservationQueryProgress(dst []byte, p ObservationQueryProgress) error {
	if len(dst) != ObservationQueryReplyHeader || p.WorkUsed > ObservationQueryMaxTrustedRows {
		return fmt.Errorf("observation query: invalid progress header size")
	}
	le := binary.LittleEndian
	copy(dst[0:4], "RGOQ")
	le.PutUint32(dst[4:8], observationQueryProgressVersion)
	le.PutUint32(dst[8:12], observationQueryFacet)
	le.PutUint32(dst[12:16], p.MapID)
	le.PutUint64(dst[16:24], p.Epoch)
	le.PutUint64(dst[24:32], p.From)
	le.PutUint64(dst[32:40], p.To)
	flags := observationQueryReplyCBOR | observationQueryReplyFlag
	if p.More {
		flags |= observationQueryReplyMore
	}
	le.PutUint32(dst[40:44], flags|(p.WorkUsed<<16))
	le.PutUint32(dst[44:48], p.ReplyBytes)
	le.PutUint64(dst[48:56], uint64(p.FullOnlyFamilies))
	return nil
}

// DecodeObservationQueryReply reads only the fixed transport receipt. The
// returned bytes are borrowed opaque CBOR and must be retained before reuse.
func DecodeObservationQueryReply(src []byte) (ObservationQueryProgress, []byte, error) {
	if len(src) <= ObservationQueryReplyHeader || len(src) > ObservationQueryMaxTrustedBytes {
		return ObservationQueryProgress{}, nil, fmt.Errorf("observation query: invalid reply size")
	}
	p, err := DecodeObservationQueryProgress(src[:ObservationQueryReplyHeader])
	if err != nil {
		return ObservationQueryProgress{}, nil, err
	}
	return p, src[ObservationQueryReplyHeader:], nil
}

// DecodeObservationQueryProgress reads the fixed receipt without decoding
// or requiring a native batch. A and B share this transport representation.
func DecodeObservationQueryProgress(src []byte) (ObservationQueryProgress, error) {
	if len(src) != ObservationQueryReplyHeader || string(src[0:4]) != "RGOQ" {
		return ObservationQueryProgress{}, fmt.Errorf("observation query: invalid progress size or magic")
	}
	le := binary.LittleEndian
	flags := le.Uint32(src[40:44])
	if (flags >> 16) > ObservationQueryMaxTrustedRows {
		return ObservationQueryProgress{}, fmt.Errorf("observation query: invalid work count")
	}
	if le.Uint32(src[4:8]) != observationQueryProgressVersion || le.Uint32(src[8:12]) != observationQueryFacet ||
		flags&^(observationQueryReplyMore|uint32(0xffff<<16)) != observationQueryReplyCBOR|observationQueryReplyFlag {
		return ObservationQueryProgress{}, fmt.Errorf("observation query: invalid reply version or flags")
	}
	return ObservationQueryProgress{MapID: le.Uint32(src[12:16]), Epoch: le.Uint64(src[16:24]), From: le.Uint64(src[24:32]), To: le.Uint64(src[32:40]), More: flags&observationQueryReplyMore != 0, WorkUsed: (flags >> 16), ReplyBytes: le.Uint32(src[44:48]), FullOnlyFamilies: FamilyMask(le.Uint64(src[48:56]))}, nil
}

// CauseName is the name of a health cause code (health.Cause.String).
func CauseName(code uint8) string { return health.Cause(code).String() }

// Food and care action facts share the Core's detached value contract.
type FoodCareProbe = behavior.FoodCareProbe
type ButcheryRead = behavior.ButcheryRead
type ButcheryCorpse = behavior.ButcheryCorpse
type MealWitness = behavior.MealWitness
type StorageZoneSpec = behavior.StorageZoneSpec
type StorageSpecial = behavior.StorageSpecial
type JobResumeToken = behavior.JobResumeToken
type JobDeliveryShare = behavior.JobDeliveryShare

// Care, equipment, livestock and crafting are exposed through an optional
// read-only ReadView.Probe() assertion until the shared Probe host adopts them.
type CareEconomyProbe = behavior.CareEconomyProbe
type NativeStack = behavior.NativeStack
type MedicalBed = behavior.MedicalBed
type MedicalOperation = behavior.MedicalOperation
type MedicalPatient = behavior.MedicalPatient
type MedicalFacts = behavior.MedicalFacts
type GearPawn = behavior.GearPawn
type GearPackItem = behavior.GearPackItem
type GearStack = behavior.GearStack
type GearFacts = behavior.GearFacts
type LivestockAnimal = behavior.LivestockAnimal
type LivestockFeed = behavior.LivestockFeed
type LivestockFacts = behavior.LivestockFacts
type AnimalCap = behavior.AnimalCap
type ProductionFacts = behavior.ProductionFacts

type HuntTargetPair = behavior.HuntTargetPair
type HuntTargetWitness = behavior.HuntTargetWitness
type HuntTargetReadinessProbe = behavior.HuntTargetReadinessProbe
