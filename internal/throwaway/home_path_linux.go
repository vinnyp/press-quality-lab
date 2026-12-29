package throwaway

import "os"

func homeFilePath(file *os.File) (string, error) { return os.Readlink(homeDescriptorPath(file.Fd())) }
