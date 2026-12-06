package utils

import (
	"crypto/aes"
	"fmt"
)

func AesEcbDecrypt(key []byte, src []byte) ([]byte, error) {
	if len(src) == 0 || len(src)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("AES 数据长度无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	dst := make([]byte, 0, len(src))
	tmp := make([]byte, aes.BlockSize)

	for i := 0; i < len(src); i += aes.BlockSize {
		block.Decrypt(tmp, src[i:i+aes.BlockSize])

		if i == len(src)-aes.BlockSize {
			pad := int(tmp[len(tmp)-1])
			if pad < 1 || pad > aes.BlockSize {
				return nil, fmt.Errorf("AES 填充无效")
			}
			for _, b := range tmp[aes.BlockSize-pad:] {
				if int(b) != pad {
					return nil, fmt.Errorf("AES 填充损坏")
				}
			}
			dst = append(dst, tmp[:aes.BlockSize-pad]...)
		} else {
			dst = append(dst, tmp...)
		}
	}

	return dst, nil
}
