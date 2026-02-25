package concrete

import "os"

type FileInput struct {
	f    *os.File
	size int64
}

func NewFileInput(f *os.File) (*FileInput, error) {
	fi, err := f.Stat()

	if err != nil {
		return nil, err
	}

	return &FileInput{
		f:    f,
		size: fi.Size(),
	}, nil
}

func (this *FileInput) Size() int64 {
	return this.size
}

func (this *FileInput) ReadAt(p []byte, off int64) (int, error) {
	return this.f.ReadAt(p, off)
}
