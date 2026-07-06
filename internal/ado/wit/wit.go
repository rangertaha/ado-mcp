// SPDX-License-Identifier: MIT

// Package wit exposes the Azure DevOps Work Item Tracking service: work item
// CRUD, WIQL queries, comments, tags and metadata (types and fields).
package wit

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "wit"

// jsonPatchContentType is required by Azure DevOps for work item create/update.
const jsonPatchContentType = "application/json-patch+json"

// service wraps the Azure DevOps clients for Work Item Tracking operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// WorkItem is a work item. Fields holds the reference-name keyed field values
// (e.g. "System.Title", "System.State", "System.AssignedTo").
type WorkItem struct {
	ID     int            `json:"id"`
	Rev    int            `json:"rev,omitempty"`
	Fields map[string]any `json:"fields,omitempty"`
	URL    string         `json:"url,omitempty"`
}

// WorkItemRef is a lightweight reference returned by WIQL queries.
type WorkItemRef struct {
	ID  int    `json:"id"`
	URL string `json:"url,omitempty"`
}

// QueryResult is the result of a WIQL query.
type QueryResult struct {
	QueryType string        `json:"queryType,omitempty"`
	WorkItems []WorkItemRef `json:"workItems,omitempty"`
	AsOf      string        `json:"asOf,omitempty"`
	Columns   []FieldRef    `json:"columns,omitempty"`
}

// FieldRef references a field by name and reference name.
type FieldRef struct {
	ReferenceName string `json:"referenceName,omitempty"`
	Name          string `json:"name,omitempty"`
}

// Comment is a work item comment.
type Comment struct {
	ID          int    `json:"id,omitempty"`
	Text        string `json:"text,omitempty"`
	CreatedBy   any    `json:"createdBy,omitempty"`
	CreatedDate string `json:"createdDate,omitempty"`
}

// commentList is the comments endpoint envelope. continuationToken (when
// non-empty) means more comments exist beyond this page -- confirmed against
// Microsoft's REST API docs, it comes back in the response body here, unlike
// the header-based continuation used by several other list endpoints.
type commentList struct {
	TotalCount        int       `json:"totalCount"`
	Comments          []Comment `json:"comments"`
	ContinuationToken string    `json:"continuationToken,omitempty"`
}

// WorkItemType describes a work item type (e.g. Bug, User Story).
type WorkItemType struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Color       string `json:"color,omitempty"`
	Icon        any    `json:"icon,omitempty"`
}

// Field describes a work item field definition.
type Field struct {
	ReferenceName string `json:"referenceName"`
	Name          string `json:"name"`
	Type          string `json:"type,omitempty"`
	ReadOnly      bool   `json:"readOnly,omitempty"`
}

// patchOp is a single JSON Patch operation for work item create/update.
//
// Value intentionally has no "omitempty": every call site always sets it,
// and omitting it would silently turn an explicit JSON null (e.g. a caller
// clearing a field) into a patch op with no "value" key at all, which is
// invalid for "add"/"replace" per RFC 6902.
type patchOp struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

// Tag is a work item tag.
type Tag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

// DeletedWorkItem is an entry in the work item recycle bin.
type DeletedWorkItem struct {
	ID          int    `json:"id"`
	Name        string `json:"name,omitempty"`
	Project     string `json:"project,omitempty"`
	Type        string `json:"type,omitempty"`
	URL         string `json:"url,omitempty"`
	DeletedBy   any    `json:"deletedBy,omitempty"`
	DeletedDate string `json:"deletedDate,omitempty"`
}

// workItemDeleteShallowRef is the shallow {id, url} reference returned by
// GET .../recyclebin with no "ids" query parameter (the
// "Get Deleted Work Item Shallow References" operation) -- confirmed against
// Microsoft's REST API docs, this variant never includes name/project/type/
// deletedBy/deletedDate; those require a second call with "ids" set (the
// "Get Deleted Work Items" operation, also a plain array).
type workItemDeleteShallowRef struct {
	ID int `json:"id"`
}

// batchRequest is a single entry in an Azure DevOps work item $batch call.
type batchRequest struct {
	Method  string            `json:"method"`
	URI     string            `json:"uri"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    []patchOp         `json:"body,omitempty"`
}

// BatchUpdateItem describes field changes for one work item in a batch update.
type BatchUpdateItem struct {
	ID     int
	Fields map[string]any
}

// Node is a classification node (area or iteration) in the project tree.
type Node struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	StructureType string `json:"structureType,omitempty"`
	Path          string `json:"path,omitempty"`
	HasChildren   bool   `json:"hasChildren,omitempty"`
	Children      any    `json:"children,omitempty"`
}

// Query describes a saved query or query folder.
type Query struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path,omitempty"`
	IsFolder bool   `json:"isFolder,omitempty"`
	Wiql     string `json:"wiql,omitempty"`
	Children any    `json:"children,omitempty"`
}

// --- Operations ---

// GetWorkItem returns a single work item, optionally expanding relations.
func (s *service) GetWorkItem(ctx context.Context, project string, id int, expand string) (*WorkItem, error) {
	q := url.Values{}
	if expand != "" {
		q.Set("$expand", expand)
	}
	var wi WorkItem
	path := fmt.Sprintf("/%s/_apis/wit/workitems/%d", url.PathEscape(project), id)
	if err := s.c.Org.GetJSON(ctx, path, q, &wi); err != nil {
		return nil, err
	}
	return &wi, nil
}

// GetWorkItems returns multiple work items by ID in a single batch request.
func (s *service) GetWorkItems(ctx context.Context, ids []int, fields []string) ([]WorkItem, error) {
	q := url.Values{}
	q.Set("ids", joinInts(ids))
	if len(fields) > 0 {
		q.Set("fields", strings.Join(fields, ","))
	} else {
		q.Set("$expand", "fields")
	}
	var out client.List[WorkItem]
	if err := s.c.Org.GetJSON(ctx, "/_apis/wit/workitems", q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// CreateWorkItem creates a work item of the given type with the supplied fields.
func (s *service) CreateWorkItem(ctx context.Context, project, witype string, fields map[string]any) (*WorkItem, error) {
	ops := make([]patchOp, 0, len(fields))
	for name, value := range fields {
		ops = append(ops, patchOp{Op: "add", Path: "/fields/" + name, Value: value})
	}
	var wi WorkItem
	path := fmt.Sprintf("/%s/_apis/wit/workitems/$%s", url.PathEscape(project), url.PathEscape(witype))
	if err := s.c.Org.PostJSONPatch(ctx, path, ops, &wi); err != nil {
		return nil, err
	}
	return &wi, nil
}

// UpdateWorkItem updates fields on an existing work item.
func (s *service) UpdateWorkItem(ctx context.Context, id int, fields map[string]any) (*WorkItem, error) {
	ops := make([]patchOp, 0, len(fields))
	for name, value := range fields {
		ops = append(ops, patchOp{Op: "add", Path: "/fields/" + name, Value: value})
	}
	var wi WorkItem
	path := fmt.Sprintf("/_apis/wit/workitems/%d", id)
	if err := s.c.Org.PatchJSON(ctx, path, nil, ops, &wi, jsonPatchContentType); err != nil {
		return nil, err
	}
	return &wi, nil
}

// DeleteWorkItem deletes (or destroys) a work item.
func (s *service) DeleteWorkItem(ctx context.Context, id int, destroy bool) error {
	q := url.Values{}
	if destroy {
		q.Set("destroy", "true")
	}
	path := fmt.Sprintf("/_apis/wit/workitems/%d", id)
	return s.c.Org.Delete(ctx, path, q, nil)
}

// workItemsBase returns the base path for work item requests, scoped to a
// project when one is given. Several work item endpoints (revisions, single
// work item gets) also work at the organization level with no project.
func workItemsBase(project string) string {
	if project == "" {
		return "/_apis/wit/workitems"
	}
	return fmt.Sprintf("/%s/_apis/wit/workitems", url.PathEscape(project))
}

// ListRevisions returns the revisions of a work item, optionally paginated
// with top/skip (either may be zero to omit).
func (s *service) ListRevisions(ctx context.Context, project string, id, top, skip int) ([]WorkItem, error) {
	q := url.Values{}
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	if skip > 0 {
		q.Set("$skip", strconv.Itoa(skip))
	}
	var out client.List[WorkItem]
	path := fmt.Sprintf("%s/%d/revisions", workItemsBase(project), id)
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetRevision returns a single revision of a work item.
func (s *service) GetRevision(ctx context.Context, project string, id, revisionNumber int) (*WorkItem, error) {
	var wi WorkItem
	path := fmt.Sprintf("%s/%d/revisions/%d", workItemsBase(project), id, revisionNumber)
	if err := s.c.Org.GetJSON(ctx, path, nil, &wi); err != nil {
		return nil, err
	}
	return &wi, nil
}

// ListDeletedWorkItems returns the work items in a project's recycle bin,
// with full detail (name, project, type, deletedBy, deletedDate).
//
// Azure DevOps splits this into two real operations, both {value,count}
// envelopes (confirmed live against the real recyclebin endpoint, which
// contradicts the docs' plain-array example response): GET recyclebin with
// no "ids" returns only shallow {id,url} references, and the full detail
// requires a second call to the same path with those IDs via "ids". This
// does both.
func (s *service) ListDeletedWorkItems(ctx context.Context, project string) ([]DeletedWorkItem, error) {
	var refs client.List[workItemDeleteShallowRef]
	path := fmt.Sprintf("/%s/_apis/wit/recyclebin", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, nil, &refs); err != nil {
		return nil, err
	}
	if len(refs.Value) == 0 {
		return nil, nil
	}
	ids := make([]string, len(refs.Value))
	for i, r := range refs.Value {
		ids[i] = strconv.Itoa(r.ID)
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	var out client.List[DeletedWorkItem]
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetDeletedWorkItem returns a single deleted work item from the recycle bin.
func (s *service) GetDeletedWorkItem(ctx context.Context, project string, id int) (*DeletedWorkItem, error) {
	var wi DeletedWorkItem
	path := fmt.Sprintf("/%s/_apis/wit/recyclebin/%d", url.PathEscape(project), id)
	if err := s.c.Org.GetJSON(ctx, path, nil, &wi); err != nil {
		return nil, err
	}
	return &wi, nil
}

// RestoreWorkItem restores a work item from the recycle bin.
func (s *service) RestoreWorkItem(ctx context.Context, project string, id int) (*DeletedWorkItem, error) {
	var wi DeletedWorkItem
	path := fmt.Sprintf("/%s/_apis/wit/recyclebin/%d", url.PathEscape(project), id)
	body := map[string]bool{"isDeleted": false}
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &wi, "application/json"); err != nil {
		return nil, err
	}
	return &wi, nil
}

// BatchUpdate updates multiple work items in a single request using the
// generic Azure DevOps work item $batch API.
func (s *service) BatchUpdate(ctx context.Context, items []BatchUpdateItem) ([]map[string]any, error) {
	reqs := make([]batchRequest, 0, len(items))
	for _, item := range items {
		ops := make([]patchOp, 0, len(item.Fields))
		for name, value := range item.Fields {
			ops = append(ops, patchOp{Op: "add", Path: "/fields/" + name, Value: value})
		}
		reqs = append(reqs, batchRequest{
			Method:  "PATCH",
			URI:     fmt.Sprintf("/_apis/wit/workitems/%d?api-version=7.1", item.ID),
			Headers: map[string]string{"Content-Type": jsonPatchContentType},
			Body:    ops,
		})
	}
	// The outer batch dispatch endpoint requires PATCH, confirmed against
	// Microsoft's REST API docs ("PATCH : .../_apis/wit/$batch") -- each
	// individual sub-request's own method (set above) is a separate concern.
	var out []map[string]any
	if err := s.c.Org.PatchJSON(ctx, "/_apis/wit/$batch", nil, reqs, &out, ""); err != nil {
		return nil, err
	}
	return out, nil
}

// Query runs a WIQL query and returns the matching work item references.
func (s *service) Query(ctx context.Context, project, wiql string, top int) (*QueryResult, error) {
	q := url.Values{}
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	body := map[string]string{"query": wiql}
	var res QueryResult
	path := fmt.Sprintf("/%s/_apis/wit/wiql", url.PathEscape(project))
	if err := s.c.Org.PostJSON(ctx, path, q, body, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// ListComments returns a page of the comments on a work item, plus the
// continuation token to fetch the next page (empty when there is none).
// top optionally bounds the page size; continuationToken resumes a previous
// call. Without paging, a work item with more comments than the server's
// default page size would have older comments silently unreachable.
func (s *service) ListComments(ctx context.Context, project string, id, top int, continuationToken string) ([]Comment, string, error) {
	q := url.Values{}
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out commentList
	path := fmt.Sprintf("/%s/_apis/wit/workItems/%d/comments", url.PathEscape(project), id)
	if err := s.c.Org.GetJSONVersion(ctx, path, q, &out, "7.1-preview.4"); err != nil {
		return nil, "", err
	}
	return out.Comments, out.ContinuationToken, nil
}

// AddComment adds a comment to a work item.
func (s *service) AddComment(ctx context.Context, project string, id int, text string) (*Comment, error) {
	var c Comment
	path := fmt.Sprintf("/%s/_apis/wit/workItems/%d/comments", url.PathEscape(project), id)
	if err := s.c.Org.PostJSONVersion(ctx, path, map[string]string{"text": text}, &c, "7.1-preview.4"); err != nil {
		return nil, err
	}
	return &c, nil
}

// ListWorkItemTypes returns the work item types defined in a project.
func (s *service) ListWorkItemTypes(ctx context.Context, project string) ([]WorkItemType, error) {
	var out client.List[WorkItemType]
	path := fmt.Sprintf("/%s/_apis/wit/workitemtypes", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListFields returns the work item field definitions in the organization.
func (s *service) ListFields(ctx context.Context) ([]Field, error) {
	var out client.List[Field]
	if err := s.c.Org.GetJSON(ctx, "/_apis/wit/fields", nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListTags returns the work item tags defined in a project.
func (s *service) ListTags(ctx context.Context, project string) ([]Tag, error) {
	var out client.List[Tag]
	path := fmt.Sprintf("/%s/_apis/wit/tags", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// DeleteTag deletes a work item tag by ID or name.
func (s *service) DeleteTag(ctx context.Context, project, tag string) error {
	path := fmt.Sprintf("/%s/_apis/wit/tags/%s", url.PathEscape(project), url.PathEscape(tag))
	return s.c.Org.Delete(ctx, path, nil, nil)
}

// ListClassificationNodes returns the classification node tree (areas or
// iterations) for a project, optionally expanded to the given depth.
func (s *service) ListClassificationNodes(ctx context.Context, project, structureGroup string, depth int) (*Node, error) {
	q := url.Values{}
	if depth > 0 {
		q.Set("$depth", strconv.Itoa(depth))
	}
	var n Node
	path := fmt.Sprintf("/%s/_apis/wit/classificationnodes/%s", url.PathEscape(project), url.PathEscape(structureGroup))
	if err := s.c.Org.GetJSON(ctx, path, q, &n); err != nil {
		return nil, err
	}
	return &n, nil
}

// ListQueries returns the saved query tree for a project, optionally expanded
// to the given depth.
func (s *service) ListQueries(ctx context.Context, project string, depth int) ([]Query, error) {
	q := url.Values{}
	if depth > 0 {
		q.Set("$depth", strconv.Itoa(depth))
	}
	var out client.List[Query]
	path := fmt.Sprintf("/%s/_apis/wit/queries", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// AddRelation adds a relation (link or attachment) to a work item.
func (s *service) AddRelation(ctx context.Context, id int, rel, relURL, comment string) (*WorkItem, error) {
	value := map[string]any{"rel": rel, "url": relURL}
	if comment != "" {
		value["attributes"] = map[string]any{"comment": comment}
	}
	ops := []patchOp{{Op: "add", Path: "/relations/-", Value: value}}
	var wi WorkItem
	path := fmt.Sprintf("/_apis/wit/workitems/%d", id)
	if err := s.c.Org.PatchJSON(ctx, path, nil, ops, &wi, jsonPatchContentType); err != nil {
		return nil, err
	}
	return &wi, nil
}

// AttachmentReference is returned after uploading a work item attachment; its
// URL can be linked to a work item with AddRelation (rel "AttachedFile").
type AttachmentReference struct {
	ID  string `json:"id,omitempty"`
	URL string `json:"url,omitempty"`
}

// CreateAttachment uploads attachment content and returns a reference.
// content is base64-encoded (as required by the MCP tool's own documented
// contract, since raw binary can't safely round-trip through a JSON
// string). The real Azure DevOps endpoint's request body is the raw byte
// stream itself (media type application/octet-stream, not base64),
// confirmed against Microsoft's REST API docs, so content must be decoded
// here before it goes on the wire -- matching the same fix already applied
// to wiki.CreateAttachment. Use AddRelation with rel "AttachedFile" and the
// returned URL to attach it to a work item.
func (s *service) CreateAttachment(ctx context.Context, project, fileName, content string) (*AttachmentReference, error) {
	raw, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, fmt.Errorf("decoding base64 content: %w", err)
	}
	q := url.Values{}
	q.Set("fileName", fileName)
	path := fmt.Sprintf("/%s/_apis/wit/attachments", url.PathEscape(project))
	var ref AttachmentReference
	if _, err := s.c.Org.Do(ctx, client.Request{
		Method:      "POST",
		Path:        path,
		Query:       q,
		Body:        bytes.NewReader(raw),
		ContentType: "application/octet-stream",
		Out:         &ref,
	}); err != nil {
		return nil, err
	}
	return &ref, nil
}

// joinInts renders a slice of ints as a comma-separated string.
func joinInts(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}
