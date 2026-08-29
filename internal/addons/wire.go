package addons

import (
	"fmt"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

// encodeData renders the addon payload with a stable key order.
func encodeData(data Data) *canonical.Object {
	payload := canonical.NewObject()
	payload.Set("version", int64(data.Version))
	payload.Set("context", encodeContext(data.Context))
	if data.Document != nil {
		payload.Set("document", encodeDocument(data.Document))
	} else {
		payload.Set("document", nil)
	}
	if data.Documents != nil {
		items := make([]any, 0, len(data.Documents))
		for _, document := range data.Documents {
			items = append(items, encodeDocument(document))
		}
		payload.Set("documents", items)
	} else {
		payload.Set("documents", nil)
	}
	return payload
}

func encodeContext(context Context) *canonical.Object {
	object := canonical.NewObject()
	object.Set("project_root", context.ProjectRoot)
	object.Set("contract_name", context.ContractName)
	object.Set("input_format", context.InputFormat)
	object.Set("output_format", context.OutputFormat)
	object.Set("addons_mode", context.AddonsMode)
	return object
}

func encodeDocument(document *Document) *canonical.Object {
	object := canonical.NewObject()
	object.Set("data", document.Data)
	object.Set("source", document.Source)
	object.Set("relative_path", document.RelativePath)
	return object
}

// decodeData reads what an addon wrote on stdout.
func decodeData(payload []byte) (*Data, error) {
	value, err := canonical.DecodeJSON(payload)
	if err != nil {
		return nil, err
	}
	object, ok := value.(*canonical.Object)
	if !ok {
		return nil, fmt.Errorf("the payload root must be an object")
	}

	data := &Data{Version: ProtocolVersion}
	if version, ok := object.Get("version"); ok {
		if number, ok := version.(int64); ok {
			data.Version = int(number)
		}
	}

	rawContext, ok := object.Get("context")
	if !ok {
		return nil, fmt.Errorf("the payload must carry context")
	}
	contextObject, ok := rawContext.(*canonical.Object)
	if !ok {
		return nil, fmt.Errorf("context must be an object")
	}
	context, err := decodeContext(contextObject)
	if err != nil {
		return nil, err
	}
	data.Context = context

	if rawDocument, ok := object.Get("document"); ok && rawDocument != nil {
		document, err := decodeDocument(rawDocument)
		if err != nil {
			return nil, err
		}
		data.Document = document
	}
	if rawDocuments, ok := object.Get("documents"); ok && rawDocuments != nil {
		items, ok := rawDocuments.([]any)
		if !ok {
			return nil, fmt.Errorf("documents must be a list")
		}
		documents := make([]*Document, 0, len(items))
		for _, item := range items {
			document, err := decodeDocument(item)
			if err != nil {
				return nil, err
			}
			documents = append(documents, document)
		}
		data.Documents = documents
	}
	return data, nil
}

func decodeContext(object *canonical.Object) (Context, error) {
	fields := map[string]*string{}
	context := Context{}
	fields["project_root"] = &context.ProjectRoot
	fields["contract_name"] = &context.ContractName
	fields["input_format"] = &context.InputFormat
	fields["output_format"] = &context.OutputFormat
	fields["addons_mode"] = &context.AddonsMode
	for _, name := range []string{
		"project_root", "contract_name", "input_format", "output_format", "addons_mode",
	} {
		value, ok := object.Get(name)
		if !ok {
			return context, fmt.Errorf("context must carry %s", name)
		}
		text, ok := value.(string)
		if !ok {
			return context, fmt.Errorf("context.%s must be a string", name)
		}
		*fields[name] = text
	}
	return context, nil
}

func decodeDocument(value any) (*Document, error) {
	object, ok := value.(*canonical.Object)
	if !ok {
		return nil, fmt.Errorf("every document must be an object")
	}
	document := &Document{}
	rawData, ok := object.Get("data")
	if !ok {
		return nil, fmt.Errorf("every document must carry data")
	}
	body, ok := rawData.(*canonical.Object)
	if !ok {
		return nil, fmt.Errorf("document.data must be an object")
	}
	document.Data = body
	for name, field := range map[string]*string{
		"source":        &document.Source,
		"relative_path": &document.RelativePath,
	} {
		raw, ok := object.Get(name)
		if !ok {
			return nil, fmt.Errorf("every document must carry %s", name)
		}
		text, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("document.%s must be a string", name)
		}
		*field = text
	}
	return document, nil
}
