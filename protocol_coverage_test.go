package emf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const protocolCoveragePath = "docs/protocol-coverage.json"

type protocolCoverageManifest struct {
	SchemaVersion     int                        `json:"schemaVersion"`
	InventoryComplete bool                       `json:"inventoryComplete"`
	Standards         []protocolCoverageStandard `json:"standards"`
	RegisteredKinds   []string                   `json:"registeredKinds"`
	PendingKinds      []string                   `json:"pendingKinds"`
	Statuses          []string                   `json:"statuses"`
	Entries           []protocolCoverageEntry    `json:"entries"`
}

type protocolCoverageStandard struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	ReleaseDate string `json:"releaseDate"`
	URL         string `json:"url"`
}

type protocolCoverageSpec struct {
	Chapter string `json:"chapter"`
	URL     string `json:"url"`
}

type protocolCoverageEntry struct {
	ID                  string               `json:"id"`
	Protocol            string               `json:"protocol"`
	Kind                string               `json:"kind"`
	Domain              string               `json:"domain,omitempty"`
	Value               uint64               `json:"value"`
	Constant            string               `json:"constant"`
	Name                string               `json:"name"`
	Spec                protocolCoverageSpec `json:"spec"`
	StructureStatus     string               `json:"structureStatus"`
	SemanticStatus      string               `json:"semanticStatus"`
	TestStatus          string               `json:"testStatus"`
	ImplementationFiles []string             `json:"implementationFiles"`
	TestFiles           []string             `json:"testFiles"`
	TestNames           []string             `json:"testNames"`
	Notes               string               `json:"notes"`
}

var coverageStatuses = map[string]bool{
	"未审计":      true,
	"结构完成":     true,
	"语义完成":     true,
	"测试完成":     true,
	"规范 no-op": true,
	"不支持":      true,
}

func TestProtocolCoverageLedger(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(protocolCoveragePath)))
	if err != nil {
		t.Fatal(err)
	}
	var manifest protocolCoverageManifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		t.Fatalf("decode protocol coverage ledger: %v", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		t.Fatalf("unexpected trailing data in protocol coverage ledger: %v", err)
	}
	if err := validateCoverageManifest(manifest); err != nil {
		t.Fatal(err)
	}

	testFunctions := make(map[string]map[string]bool)
	seenIDs := make(map[string]bool)
	seenEntries := make(map[string]bool)
	counts := make(map[string]struct{ total, structure, semantic, tests int })
	for _, entry := range manifest.Entries {
		if seenIDs[entry.ID] {
			t.Errorf("duplicate coverage id %q", entry.ID)
		}
		seenIDs[entry.ID] = true
		key := entry.Protocol + "/" + entry.Kind + "/" + entry.Domain + "/" + entry.Constant
		if seenEntries[key] {
			t.Errorf("duplicate coverage entry %q", key)
		}
		seenEntries[key] = true
		if err := validateCoverageEntry(entry, root, testFunctions); err != nil {
			t.Errorf("%s: %v", entry.ID, err)
		}
		groupKey := entry.Protocol + "/" + entry.Kind + "/" + entry.Domain
		count := counts[groupKey]
		count.total++
		if entry.StructureStatus == "结构完成" {
			count.structure++
		}
		if entry.SemanticStatus == "语义完成" || entry.SemanticStatus == "规范 no-op" {
			count.semantic++
		}
		if entry.TestStatus == "测试完成" {
			count.tests++
		}
		counts[groupKey] = count
	}
	if t.Failed() {
		return
	}
	if err := compareCoverageInventory(manifest.Entries); err != nil {
		t.Fatal(err)
	}
	groups := make([]string, 0, len(counts))
	for group := range counts {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	for _, group := range groups {
		count := counts[group]
		t.Logf("%s: structure %d/%d, semantics %d/%d, tests %d/%d",
			group, count.structure, count.total, count.semantic, count.total, count.tests, count.total)
	}
}

func validateCoverageManifest(manifest protocolCoverageManifest) error {
	if manifest.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schemaVersion %d", manifest.SchemaVersion)
	}
	if manifest.InventoryComplete && len(manifest.PendingKinds) != 0 {
		return fmt.Errorf("inventory marked complete with pending kinds %v", manifest.PendingKinds)
	}
	if !manifest.InventoryComplete && len(manifest.PendingKinds) == 0 {
		return fmt.Errorf("pendingKinds must state incomplete protocol inventory categories")
	}
	expectedRegisteredKinds := map[string]bool{
		"record": true, "objectType": true, "objectDataSubtype": true,
		"enumeration": true, "flag": true,
	}
	if len(manifest.RegisteredKinds) != len(expectedRegisteredKinds) {
		return fmt.Errorf("registeredKinds must list all five supported inventory kinds")
	}
	for _, kind := range manifest.RegisteredKinds {
		if !expectedRegisteredKinds[kind] {
			return fmt.Errorf("unexpected registered kind %q", kind)
		}
		delete(expectedRegisteredKinds, kind)
	}
	if len(expectedRegisteredKinds) != 0 {
		return fmt.Errorf("registeredKinds is missing %v", expectedRegisteredKinds)
	}
	pendingKinds := make(map[string]bool)
	for _, kind := range manifest.PendingKinds {
		if kind != "enumeration" && kind != "flag" {
			return fmt.Errorf("unknown pending kind %q", kind)
		}
		if pendingKinds[kind] {
			return fmt.Errorf("duplicate pending kind %q", kind)
		}
		pendingKinds[kind] = true
	}
	if !manifest.InventoryComplete {
		for _, kind := range []string{"enumeration", "flag"} {
			if !pendingKinds[kind] {
				return fmt.Errorf("pendingKinds is missing %q", kind)
			}
		}
	}
	standards := map[string]string{"MS-EMF": "18.0", "MS-EMFPLUS": "20.0"}
	if len(manifest.Standards) != len(standards) {
		return fmt.Errorf("standards list has %d entries, want %d", len(manifest.Standards), len(standards))
	}
	seenStandards := make(map[string]bool)
	for _, standard := range manifest.Standards {
		if version, ok := standards[standard.ID]; !ok || standard.Version != version {
			return fmt.Errorf("unexpected standard baseline %q version %q", standard.ID, standard.Version)
		}
		if seenStandards[standard.ID] {
			return fmt.Errorf("duplicate standard baseline %q", standard.ID)
		}
		seenStandards[standard.ID] = true
		if standard.ReleaseDate != "2024-04-23" || !strings.HasPrefix(standard.URL, "https://") {
			return fmt.Errorf("invalid standard reference for %s", standard.ID)
		}
	}
	seenStatuses := make(map[string]bool)
	for _, status := range manifest.Statuses {
		if !coverageStatuses[status] {
			return fmt.Errorf("unknown status %q", status)
		}
		if seenStatuses[status] {
			return fmt.Errorf("duplicate status %q", status)
		}
		seenStatuses[status] = true
	}
	for status := range coverageStatuses {
		found := false
		for _, listed := range manifest.Statuses {
			if listed == status {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("status %q is missing from manifest vocabulary", status)
		}
	}
	return nil
}

func validateCoverageEntry(entry protocolCoverageEntry, root string, testFunctions map[string]map[string]bool) error {
	if entry.ID == "" || entry.Constant == "" || entry.Name == "" || entry.Notes == "" {
		return fmt.Errorf("missing id, constant, name, or notes")
	}
	if entry.Protocol != "MS-EMF" && entry.Protocol != "MS-EMFPLUS" {
		return fmt.Errorf("unknown protocol %q", entry.Protocol)
	}
	if entry.Kind != "record" && entry.Kind != "objectType" &&
		entry.Kind != "objectDataSubtype" && entry.Kind != "enumeration" && entry.Kind != "flag" {
		return fmt.Errorf("unknown registered kind %q", entry.Kind)
	}
	if entry.Kind == "objectDataSubtype" && entry.Protocol != "MS-EMFPLUS" {
		return fmt.Errorf("object data subtype requires the EMF+ protocol")
	}
	if (entry.Kind == "objectDataSubtype" || entry.Kind == "enumeration" || entry.Kind == "flag") &&
		entry.Domain == "" {
		return fmt.Errorf("categorized entry requires a domain")
	}
	if (entry.Kind == "record" || entry.Kind == "objectType") && entry.Domain != "" {
		return fmt.Errorf("domain is not valid for this kind")
	}
	if entry.Spec.Chapter == "" || !strings.HasPrefix(entry.Spec.URL, "https://") {
		return fmt.Errorf("missing specification chapter or URL")
	}
	var wantID string
	if entry.Kind == "objectDataSubtype" || entry.Kind == "enumeration" || entry.Kind == "flag" {
		wantID = entry.Protocol + ":" + entry.Kind + ":" + entry.Domain + ":" + entry.Constant
	} else {
		valueID := strconv.FormatUint(entry.Value, 10)
		if entry.Protocol == "MS-EMFPLUS" {
			valueID = strings.ToUpper(strconv.FormatUint(entry.Value, 16))
		}
		wantID = entry.Protocol + ":" + entry.Kind + ":" + valueID
	}
	if entry.ID != wantID {
		return fmt.Errorf("id %q does not match protocol, kind, and value", entry.ID)
	}
	if !coverageStatuses[entry.StructureStatus] ||
		!coverageStatuses[entry.SemanticStatus] ||
		!coverageStatuses[entry.TestStatus] {
		return fmt.Errorf("unknown coverage status")
	}
	if (entry.SemanticStatus == "语义完成" || entry.SemanticStatus == "规范 no-op") &&
		entry.StructureStatus != "结构完成" {
		return fmt.Errorf("semantic status requires completed structure")
	}
	if entry.TestStatus == "测试完成" &&
		(entry.StructureStatus != "结构完成" ||
			(entry.SemanticStatus != "语义完成" && entry.SemanticStatus != "规范 no-op")) {
		return fmt.Errorf("test status requires completed structure and semantics")
	}
	if len(entry.ImplementationFiles) == 0 || len(entry.TestFiles) == 0 || len(entry.TestNames) == 0 {
		return fmt.Errorf("missing implementation or test links")
	}
	for _, file := range append(append([]string(nil), entry.ImplementationFiles...), entry.TestFiles...) {
		if err := validateCoverageFile(file, root); err != nil {
			return err
		}
	}
	for _, name := range entry.TestNames {
		found := false
		for _, file := range entry.TestFiles {
			functions, err := readTestFunctions(filepath.Join(root, filepath.FromSlash(file)), file, testFunctions)
			if err != nil {
				return err
			}
			if functions[name] {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("test %q is not declared by linked test files", name)
		}
	}
	return nil
}

func validateCoverageFile(file, root string) error {
	cleaned := filepath.ToSlash(filepath.Clean(file))
	if file == "" || filepath.IsAbs(file) || cleaned == ".." || strings.HasPrefix(cleaned, "../") ||
		strings.Contains(file, ":") || strings.Contains(file, "\\") {
		return fmt.Errorf("invalid repository-relative file link %q", file)
	}
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return fmt.Errorf("linked file %q: %w", file, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("linked path %q is not a file", file)
	}
	return nil
}

func readTestFunctions(filePath, cacheKey string, cache map[string]map[string]bool) (map[string]bool, error) {
	if functions, ok := cache[cacheKey]; ok {
		return functions, nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), filePath, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse linked test file %q: %w", cacheKey, err)
	}
	functions := make(map[string]bool)
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			functions[fn.Name.Name] = true
		}
	}
	cache[cacheKey] = functions
	return functions, nil
}

func compareCoverageInventory(entries []protocolCoverageEntry) error {
	records, err := readCoverageConstants("records.go", "")
	if err != nil {
		return err
	}
	plusRecords, err := readCoverageConstants("emfplus.go", "EmfPlusRecordType")
	if err != nil {
		return err
	}
	plusTypes, err := readCoverageConstants("emfplus_types.go", "")
	if err != nil {
		return err
	}
	types, err := readCoverageConstants("types.go", "")
	if err != nil {
		return err
	}
	inventory := make(map[string]map[string]uint64)
	add := func(protocol, kind, domain, name string, value uint64) {
		group := protocol + "/" + kind + "/" + domain
		if inventory[group] == nil {
			inventory[group] = make(map[string]uint64)
		}
		inventory[group][name] = value
	}
	for name, value := range records {
		if strings.HasPrefix(name, "EMR_") {
			add("MS-EMF", "record", "", name, value)
			continue
		}
		if info, ok := protocolConstantInfo(name); ok {
			add(info.protocol, info.kind, info.domain, name, value)
		}
	}
	for name, value := range plusRecords {
		add("MS-EMFPLUS", "record", "", name, value)
	}
	for name, value := range plusTypes {
		if info, ok := protocolConstantInfo(name); ok {
			add(info.protocol, info.kind, info.domain, name, value)
		}
	}
	for name, value := range types {
		if info, ok := protocolConstantInfo(name); ok {
			add(info.protocol, info.kind, info.domain, name, value)
		}
	}
	found := make(map[string]map[string]protocolCoverageEntry)
	for _, entry := range entries {
		group := entry.Protocol + "/" + entry.Kind + "/" + entry.Domain
		if inventory[group] == nil {
			return fmt.Errorf("unexpected inventory group %q", group)
		}
		if found[group] == nil {
			found[group] = make(map[string]protocolCoverageEntry)
		}
		if _, exists := found[group][entry.Constant]; exists {
			return fmt.Errorf("duplicate source constant %s in %s", entry.Constant, group)
		}
		found[group][entry.Constant] = entry
	}
	for group, constants := range inventory {
		registered := found[group]
		if len(registered) != len(constants) {
			return fmt.Errorf("%s has %d ledger entries, source defines %d constants",
				group, len(registered), len(constants))
		}
		seenValues := make(map[uint64]string)
		for name, value := range constants {
			entry, ok := registered[name]
			if !ok {
				return fmt.Errorf("%s constant %s is missing from ledger", group, name)
			}
			if entry.Value != value {
				return fmt.Errorf("%s value for %s is %d, want %d", group, name, entry.Value, value)
			}
			if entry.Kind == "record" || entry.Kind == "objectType" {
				if previous, exists := seenValues[value]; exists {
					return fmt.Errorf("%s constants %s and %s share value %d", group, previous, name, value)
				}
				seenValues[value] = name
			}
			if err := validateCoverageName(entry); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

func validateCoverageName(entry protocolCoverageEntry) error {
	switch entry.Protocol + "/" + entry.Kind {
	case "MS-EMF/record":
		if entry.Name != RecordName(uint32(entry.Value)) {
			return fmt.Errorf("name is %q, source name is %q", entry.Name, RecordName(uint32(entry.Value)))
		}
	case "MS-EMFPLUS/record":
		if entry.Name != EMFPlusRecordName(uint16(entry.Value)) {
			return fmt.Errorf("name is %q, source name is %q", entry.Name, EMFPlusRecordName(uint16(entry.Value)))
		}
	case "MS-EMFPLUS/objectType":
		names := map[string]string{
			"plusObjInvalid": "Invalid", "plusObjBrush": "Brush", "plusObjPen": "Pen",
			"plusObjPath": "Path", "plusObjRegion": "Region", "plusObjImage": "Image",
			"plusObjFont": "Font", "plusObjStringFormat": "StringFormat",
			"plusObjImageAttrs": "ImageAttributes", "plusObjCustomLineCap": "CustomLineCap",
		}
		if entry.Name != names[entry.Constant] {
			return fmt.Errorf("object type name is %q, want %q", entry.Name, names[entry.Constant])
		}
	case "MS-EMFPLUS/objectDataSubtype":
		domain, prefix, ok := objectDataSubtypeDomain(entry.Constant)
		if !ok || entry.Domain != domain {
			return fmt.Errorf("object data subtype has wrong domain %q", entry.Domain)
		}
		if entry.Name != strings.TrimPrefix(entry.Constant, prefix) {
			return fmt.Errorf("object data subtype name is %q, want %q",
				entry.Name, strings.TrimPrefix(entry.Constant, prefix))
		}
	case "MS-EMF/enumeration", "MS-EMF/flag", "MS-EMFPLUS/enumeration", "MS-EMFPLUS/flag":
		info, ok := protocolConstantInfo(entry.Constant)
		if !ok || info.protocol != entry.Protocol || info.kind != entry.Kind || info.domain != entry.Domain {
			return fmt.Errorf("constant has unexpected protocol domain %q/%q", entry.Kind, entry.Domain)
		}
		if entry.Name != strings.TrimPrefix(entry.Constant, info.prefix) || entry.Spec.Chapter != info.chapter {
			return fmt.Errorf("name or specification chapter does not match the constant domain")
		}
	}
	return nil
}

type protocolConstantMetadata struct {
	protocol string
	kind     string
	domain   string
	prefix   string
	chapter  string
}

func protocolConstantInfo(name string) (protocolConstantMetadata, bool) {
	emf := func(kind, domain, prefix string) (protocolConstantMetadata, bool) {
		return protocolConstantMetadata{
			protocol: "MS-EMF", kind: kind, domain: domain, prefix: prefix,
			chapter: "GDI " + domain + " values (MS-EMF cross-reference pending)",
		}, true
	}
	plus := func(kind, domain, prefix, chapter string) (protocolConstantMetadata, bool) {
		return protocolConstantMetadata{
			protocol: "MS-EMFPLUS", kind: kind, domain: domain, prefix: prefix,
			chapter: chapter,
		}, true
	}
	switch {
	case strings.HasPrefix(name, "MM_"):
		return emf("enumeration", "MappingMode", "MM_")
	case strings.HasPrefix(name, "BS_"):
		return emf("enumeration", "BrushStyle", "BS_")
	case strings.HasPrefix(name, "R2_"):
		return emf("enumeration", "BinaryRasterOperation", "R2_")
	case strings.HasPrefix(name, "PS_"):
		switch name {
		case "PS_SOLID", "PS_DASH", "PS_DOT", "PS_DASHDOT", "PS_DASHDOTDOT",
			"PS_NULL", "PS_INSIDEFRAME", "PS_USERSTYLE", "PS_ALTERNATE", "PS_COSMETIC":
			return emf("enumeration", "PenStyle", "PS_")
		default:
			return emf("flag", "PenStyleFields", "PS_")
		}
	case strings.HasPrefix(name, "HS_"):
		// HatchStyle values used by LogPenEx (MS-EMF §2.1.17); the GDI
		// enumeration cross-reference still needs a dedicated audit.
		return emf("enumeration", "HatchStyle", "HS_")
	case strings.HasPrefix(name, "TA_"):
		return emf("flag", "TextAlignmentMode", "TA_")
	case name == "ALTERNATE" || name == "WINDING":
		return emf("enumeration", "PolygonFillMode", "")
	case strings.HasPrefix(name, "AD_"):
		return protocolConstantMetadata{
			protocol: "MS-EMF", kind: "enumeration", domain: "ArcDirection",
			prefix: "AD_", chapter: "§2.1.2 ArcDirection",
		}, true
	case strings.HasPrefix(name, "CA_"):
		return protocolConstantMetadata{
			protocol: "MS-EMF", kind: "flag", domain: "ColorAdjustment",
			prefix: "CA_", chapter: "§2.1.5 ColorAdjustment",
		}, true
	case strings.HasPrefix(name, "ILLUMINANT_"):
		return protocolConstantMetadata{
			protocol: "MS-EMF", kind: "enumeration", domain: "Illuminant",
			prefix: "ILLUMINANT_", chapter: "§2.1.19 Illuminant",
		}, true
	case strings.HasPrefix(name, "FLOODFILL"):
		return protocolConstantMetadata{
			protocol: "MS-EMF", kind: "enumeration", domain: "FloodFill",
			prefix: "FLOODFILL", chapter: "§2.1.13 FloodFill",
		}, true
	case strings.HasPrefix(name, "ETO_"):
		return emf("flag", "ExtTextOutOptions", "ETO_")
	case strings.HasPrefix(name, "GM_"):
		return emf("enumeration", "GraphicsMode", "GM_")
	case strings.HasPrefix(name, "BK_"):
		return emf("enumeration", "BackgroundMode", "BK_")
	case strings.HasPrefix(name, "Dib"):
		return protocolConstantMetadata{
			protocol: "MS-EMF", kind: "enumeration", domain: "DIBColors",
			prefix: "Dib", chapter: "§2.1.6 DIBColors",
		}, true
	case strings.HasPrefix(name, "Rgn"):
		return protocolConstantMetadata{
			protocol: "MS-EMF", kind: "enumeration", domain: "RegionCombineMode",
			prefix: "Rgn", chapter: "§2.1.23 RegionCombineMode",
		}, true
	case strings.HasPrefix(name, "plusObj"):
		return protocolConstantMetadata{protocol: "MS-EMFPLUS", kind: "objectType"}, true
	case strings.HasPrefix(name, "plusPaletteStyle"):
		return plus("flag", "PaletteStyleFlags", "plusPaletteStyle", "§2.1.2.5 PaletteStyle")
	case strings.HasPrefix(name, "plusCombine"):
		return plus("enumeration", "CombineMode", "plusCombine", "§2.1.1 CombineMode")
	case strings.HasPrefix(name, "plusUnit"):
		return plus("enumeration", "UnitType", "plusUnit", "§2.1.1 UnitType")
	case strings.HasPrefix(name, "plusBrushData") ||
		name == "plusTextureBrushDataMask" || name == "plusPathGradientDataMask" ||
		name == "plusLinearGradientDataMask":
		if strings.HasPrefix(name, "plusBrushData") {
			return plus("flag", "BrushDataFlags", "plusBrushData", "§2.1.2.1 BrushData Flags")
		}
		return plus("flag", "BrushDataFlags", "plus", "§2.1.2.1 BrushData Flags")
	case strings.HasPrefix(name, "plusPenData"):
		return plus("flag", "PenDataFlags", "plusPenData", "§2.1.2.2 PenData Flags")
	case strings.HasPrefix(name, "plusWrapMode"):
		return plus("enumeration", "WrapMode", "plusWrapMode", "§2.1.1.33 WrapMode")
	case strings.HasPrefix(name, "plusPathPointType"):
		switch strings.TrimPrefix(name, "plusPathPointType") {
		case "Start", "Line", "Bezier":
			return plus("enumeration", "PathPointType", "plusPathPointType", "§2.1.2.6 PathPointType")
		default:
			return plus("flag", "PathPointTypeFlags", "plusPathPointType", "§2.1.2.6 PathPointType")
		}
	case name == "plusFlagPostMultiply":
		return plus("flag", "TransformRecordFlags", "plusFlag", "§2.3.9 Transform Records")
	case strings.HasPrefix(name, "plusFlag"):
		return plus("flag", "RecordFlags", "plusFlag", "§2.3")
	case strings.HasPrefix(name, "plusPathFlag"):
		return plus("flag", "PathFlags", "plusPathFlag", "§2.3.6.1 EmfPlusPath")
	case strings.HasPrefix(name, "plusSmoothing"):
		return plus("enumeration", "SmoothingMode", "plusSmoothing", "§2.1.1 SmoothingMode")
	case strings.HasPrefix(name, "plusCompositing"):
		return plus("enumeration", "CompositingMode", "plusCompositing", "§2.1.1 CompositingMode")
	case strings.HasPrefix(name, "plusCap"):
		if name == "plusCapAnchorMask" {
			return plus("flag", "LineCapFlags", "plusCap", "§2.1.1 LineCapType")
		}
		return plus("enumeration", "LineCapType", "plusCap", "§2.1.1 LineCapType")
	case strings.HasPrefix(name, "plusJoin"):
		return plus("enumeration", "LineJoinType", "plusJoin", "§2.1.1 LineJoinType")
	case strings.HasPrefix(name, "plusLineStyle"):
		return plus("enumeration", "LineStyle", "plusLineStyle", "§2.1.1 LineStyle")
	case strings.HasPrefix(name, "plusDashedCap"):
		return plus("enumeration", "DashedLineCapType", "plusDashedCap", "§2.1.1 DashedLineCapType")
	case strings.HasPrefix(name, "plusPenAlignment"):
		return plus("enumeration", "PenAlignment", "plusPenAlignment", "§2.1.1 PenAlignment")
	case strings.HasPrefix(name, "plusPixel"):
		return plus("enumeration", "PixelFormat", "plusPixel", "§2.1.1 PixelFormat")
	default:
		if domain, _, ok := objectDataSubtypeDomain(name); ok {
			return protocolConstantMetadata{
				protocol: "MS-EMFPLUS", kind: "objectDataSubtype", domain: domain,
			}, true
		}
		return protocolConstantMetadata{}, false
	}
}

func objectDataSubtypeDomain(name string) (domain, prefix string, ok bool) {
	switch {
	case strings.HasPrefix(name, "plusBrush") && !strings.HasPrefix(name, "plusBrushData"):
		return "BrushType", "plusBrush", true
	case strings.HasPrefix(name, "plusBitmapData"):
		return "BitmapDataType", "plusBitmapData", true
	case strings.HasPrefix(name, "plusImageData"):
		return "ImageDataType", "plusImageData", true
	case strings.HasPrefix(name, "plusMetafileData"):
		return "MetafileDataType", "plusMetafileData", true
	case strings.HasPrefix(name, "plusRegion"):
		return "RegionNodeDataType", "plusRegion", true
	default:
		return "", "", false
	}
}

func readCoverageConstants(fileName, prefix string) (map[string]uint64, error) {
	file, err := parser.ParseFile(token.NewFileSet(), fileName, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse constants from %s: %w", fileName, err)
	}
	constantValues := make(map[string]constant.Value)
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		var previousValues []ast.Expr
		for specIndex, spec := range gen.Specs {
			values, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			expressions := values.Values
			if len(expressions) == 0 {
				expressions = previousValues
			} else {
				previousValues = expressions
			}
			if len(expressions) != len(values.Names) {
				return nil, fmt.Errorf("constant declaration in %s has mismatched names and values", fileName)
			}
			for i, ident := range values.Names {
				if _, exists := constantValues[ident.Name]; exists {
					return nil, fmt.Errorf("duplicate constant %s in %s", ident.Name, fileName)
				}
				value, err := evalCoverageConstant(expressions[i], constantValues, specIndex)
				if err != nil {
					return nil, fmt.Errorf("evaluate constant %s in %s: %w", ident.Name, fileName, err)
				}
				constantValues[ident.Name] = value
			}
		}
	}
	constants := make(map[string]uint64)
	for name, value := range constantValues {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		number, ok := constant.Uint64Val(value)
		if !ok {
			return nil, fmt.Errorf("constant %s in %s is not a non-negative integer", name, fileName)
		}
		constants[name] = number
	}
	return constants, nil
}

func evalCoverageConstant(expr ast.Expr, constants map[string]constant.Value, iotaValue int) (constant.Value, error) {
	switch expr := expr.(type) {
	case *ast.BasicLit:
		value := constant.MakeFromLiteral(expr.Value, expr.Kind, 0)
		if value.Kind() == constant.Unknown {
			return nil, fmt.Errorf("unsupported literal %q", expr.Value)
		}
		return value, nil
	case *ast.Ident:
		if expr.Name == "iota" {
			return constant.MakeInt64(int64(iotaValue)), nil
		}
		value, ok := constants[expr.Name]
		if !ok {
			return nil, fmt.Errorf("unresolved identifier %s", expr.Name)
		}
		return value, nil
	case *ast.ParenExpr:
		return evalCoverageConstant(expr.X, constants, iotaValue)
	case *ast.UnaryExpr:
		value, err := evalCoverageConstant(expr.X, constants, iotaValue)
		if err != nil {
			return nil, err
		}
		return constant.UnaryOp(expr.Op, value, 0), nil
	case *ast.BinaryExpr:
		x, err := evalCoverageConstant(expr.X, constants, iotaValue)
		if err != nil {
			return nil, err
		}
		y, err := evalCoverageConstant(expr.Y, constants, iotaValue)
		if err != nil {
			return nil, err
		}
		if expr.Op == token.SHL || expr.Op == token.SHR {
			shift, ok := constant.Uint64Val(y)
			if !ok || uint64(uint(shift)) != shift {
				return nil, fmt.Errorf("invalid shift count")
			}
			return constant.Shift(x, expr.Op, uint(shift)), nil
		}
		value := constant.BinaryOp(x, expr.Op, y)
		if value.Kind() == constant.Unknown {
			return nil, fmt.Errorf("unsupported binary expression")
		}
		return value, nil
	default:
		return nil, fmt.Errorf("unsupported expression %T", expr)
	}
}

func TestEvalCoverageConstantExpressions(t *testing.T) {
	constants := map[string]constant.Value{"base": constant.MakeInt64(7)}
	tests := []struct {
		expression string
		iotaValue  int
		want       uint64
	}{
		{expression: "iota", iotaValue: 3, want: 3},
		{expression: "base", want: 7},
		{expression: "base | 0x10", want: 23},
		{expression: "1 << 4", want: 16},
	}
	for _, test := range tests {
		t.Run(test.expression, func(t *testing.T) {
			expr, err := parser.ParseExpr(test.expression)
			if err != nil {
				t.Fatal(err)
			}
			value, err := evalCoverageConstant(expr, constants, test.iotaValue)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := constant.Uint64Val(value)
			if !ok || got != test.want {
				t.Fatalf("value = %d (ok=%t), want %d", got, ok, test.want)
			}
		})
	}
}

func TestReadCoverageConstantsEvaluatesProtocolExpressions(t *testing.T) {
	plus, err := readCoverageConstants("emfplus_types.go", "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]uint64{
		"plusWrapModeTile": 0, "plusWrapModeTileFlipX": 1, "plusWrapModeTileFlipY": 2,
		"plusWrapModeTileFlipXY": 3, "plusWrapModeClamp": 4,
		"plusTextureBrushDataMask": 0x182, "plusPenDataMask": 0x1fff,
	} {
		if plus[name] != want {
			t.Errorf("%s = %#x, want %#x", name, plus[name], want)
		}
	}
	records, err := readCoverageConstants("records.go", "")
	if err != nil {
		t.Fatal(err)
	}
	if records["BS_HOLLOW"] != records["BS_NULL"] {
		t.Errorf("BS_HOLLOW = %d, BS_NULL = %d", records["BS_HOLLOW"], records["BS_NULL"])
	}
}

func TestProtocolCoverageManifestCompletionState(t *testing.T) {
	data, err := os.ReadFile(protocolCoveragePath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest protocolCoverageManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.InventoryComplete = true
	manifest.PendingKinds = nil
	if err := validateCoverageManifest(manifest); err != nil {
		t.Fatalf("complete inventory rejected: %v", err)
	}
}

func TestProtocolCoverageValidationRejectsBadEvidence(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	functions := make(map[string]map[string]bool)
	valid := protocolCoverageEntry{
		ID: "MS-EMF:record:1", Protocol: "MS-EMF", Kind: "record", Value: EMR_HEADER,
		Constant: "EMR_HEADER", Name: "EMR_HEADER",
		Spec:            protocolCoverageSpec{Chapter: "§2.1.1", URL: "https://example.invalid/spec"},
		StructureStatus: "未审计", SemanticStatus: "未审计", TestStatus: "未审计",
		ImplementationFiles: []string{"records.go"},
		TestFiles:           []string{"core_test.go"}, TestNames: []string{"TestRecordNames"},
		Notes: "fixture",
	}
	cases := []struct {
		name   string
		change func(*protocolCoverageEntry)
	}{
		{"unknown status", func(entry *protocolCoverageEntry) { entry.SemanticStatus = "done" }},
		{"missing test link", func(entry *protocolCoverageEntry) { entry.TestFiles = nil }},
		{"missing test file", func(entry *protocolCoverageEntry) { entry.TestFiles = []string{"missing_test.go"} }},
		{"missing test name", func(entry *protocolCoverageEntry) { entry.TestNames = []string{"TestMissingCoverageLink"} }},
		{"semantic without structure", func(entry *protocolCoverageEntry) { entry.SemanticStatus = "语义完成" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := valid
			entry.ImplementationFiles = append([]string(nil), valid.ImplementationFiles...)
			entry.TestFiles = append([]string(nil), valid.TestFiles...)
			entry.TestNames = append([]string(nil), valid.TestNames...)
			tc.change(&entry)
			if err := validateCoverageEntry(entry, root, functions); err == nil {
				t.Fatal("invalid evidence accepted")
			}
		})
	}
}
