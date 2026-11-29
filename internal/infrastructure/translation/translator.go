package translation

import (
	"fmt"
	"sync"

	"github.com/go-playground/locales/fa_IR"
	ut "github.com/go-playground/universal-translator"
)

type Translator struct {
	catalog *ut.UniversalTranslator
}

// The catalog is immutable after registration and shared by all requests.
var defaultTranslator = sync.OnceValue(func() *Translator {
	catalog := ut.New(fa_IR.New())
	persian := catalog.GetFallback()
	addTranslations(persian, "", Persian)

	for key, message := range apiMessages {
		addMessage(persian, key, message)
	}

	return &Translator{catalog: catalog}
})

func NewTranslator() *Translator {
	return defaultTranslator()
}

func (t *Translator) GetTranslator() ut.Translator {
	return t.catalog.GetFallback()
}

func addTranslations(translator ut.Translator, prefix string, messages map[string]interface{}) {
	for key, message := range messages {
		if prefix != "" {
			key = prefix + "." + key
		}
		switch value := message.(type) {
		case map[string]interface{}:
			addTranslations(translator, key, value)
		case string:
			addMessage(translator, key, value)
		}
	}
}

func addMessage(translator ut.Translator, key, message string) {
	if err := translator.Add(key, message, false); err != nil {
		panic(fmt.Errorf("register translation %s for %s: %w", key, translator.Locale(), err))
	}
}
