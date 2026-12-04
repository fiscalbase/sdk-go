package contract

import (
	"context"
	"io"
	"mime/multipart"
)

// EcCreateImportMultipartWithResponse sends the typed multipart alternative
// to EcCreateImportWithResponse (JSON). It streams each file once and does
// not load the entire import into memory.
func (c *ClientWithResponses) EcCreateImportMultipartWithResponse(ctx context.Context, params *EcCreateImportParams, body EcCreateImportMultipartRequestBody, editors ...RequestEditorFn) (*EcCreateImportResponse, error) {
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	media := form.FormDataContentType()
	done := make(chan struct{})
	defer func() { reader.Close(); <-done }()
	go func() {
		defer close(done)
		writer.CloseWithError(writeImport(form, body))
	}()
	return c.EcCreateImportWithBodyWithResponse(ctx, params, media, reader, editors...)
}

func writeImport(form *multipart.Writer, body EcCreateImportMultipartRequestBody) error {
	for _, file := range body.File {
		part, err := form.CreateFormFile("file", file.Filename())
		if err != nil {
			return err
		}
		src, err := file.Reader()
		if err != nil {
			return err
		}
		_, err = io.Copy(part, src)
		src.Close()
		if err != nil {
			return err
		}
	}
	return form.Close()
}
