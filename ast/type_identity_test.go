package ast

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQualifiedTypeKeysAndProtocolIdentity(t *testing.T) {
	t.Run("built-in prelude defs belong to core package", func(t *testing.T) {
		assert.Equal(t, "core", OptionDef.PackageID)
		assert.Equal(t, "core", ResultDef.PackageID)
		assert.Equal(t, "core", Utf8ErrorDef.PackageID)
		assert.Equal(t, "core", SendErrorDef.PackageID)
		assert.Equal(t, "core", TimeoutErrorDef.PackageID)

		eq := NewBuiltinEqProtocol(nil)
		assert.Equal(t, "core", eq.PackageID)
		toStr := NewBuiltinToStrProtocol(nil)
		assert.Equal(t, "core", toStr.PackageID)
	})

	t.Run("nominal and enum TypeKey, ExactTagForType, and RuntimeTypeTag qualify by ModuleKey", func(t *testing.T) {
		tok := &tokens.Token{Literal: "User"}
		sym := &Symbol{Token: tok, Value: "User"}

		defA := &NominalDef{
			Token:     tok,
			Name:      sym,
			PackageID: "github.com/org/a",
			ModuleKey: "pkg:github.com/org/a@local",
			IsStruct:  true,
		}
		defA.ZeroType = &NominalType{Token: tok, Def: defA}

		defB := &NominalDef{
			Token:     tok,
			Name:      sym,
			PackageID: "github.com/org/b",
			ModuleKey: "pkg:github.com/org/b@local",
			IsStruct:  true,
		}
		defB.ZeroType = &NominalType{Token: tok, Def: defB}

		defTop := &NominalDef{
			Token:    tok,
			Name:     sym,
			IsStruct: true,
		}
		defTop.ZeroType = &NominalType{Token: tok, Def: defTop}

		assert.Equal(t, "Nominal:pkg:github.com/org/a@local::User", TypeKey(defA.ZeroType))
		assert.Equal(t, "Nominal:pkg:github.com/org/b@local::User", TypeKey(defB.ZeroType))
		assert.Equal(t, "Nominal:User", TypeKey(defTop.ZeroType))
		assert.NotEqual(t, TypeKey(defA.ZeroType), TypeKey(defB.ZeroType))

		tagA, exactA := ExactTagForType(defA.ZeroType)
		tagB, exactB := ExactTagForType(defB.ZeroType)
		require.True(t, exactA)
		require.True(t, exactB)
		assert.Equal(t, "Nominal:pkg:github.com/org/a@local::User", tagA)
		assert.Equal(t, "Nominal:pkg:github.com/org/b@local::User", tagB)

		rtA, rtExactA := RuntimeTypeTag(&NominalValue{Def: defA})
		rtB, rtExactB := RuntimeTypeTag(&NominalValue{Def: defB})
		require.True(t, rtExactA)
		require.True(t, rtExactB)
		assert.Equal(t, tagA, rtA)
		assert.Equal(t, tagB, rtB)

		// Parameterized nominal type includes module key and type args.
		genDef := &NominalDef{
			Token:      tok,
			Name:       &Symbol{Token: tok, Value: "Box"},
			PackageID:  "github.com/org/a",
			ModuleKey:  "pkg:github.com/org/a@local",
			TypeParams: []string{"t"},
		}
		genType := &NominalType{Def: genDef, TypeArgs: []TypeAsserter{AIntType}}
		assert.Equal(t, "Nominal:pkg:github.com/org/a@local::Box[Int]", TypeKey(genType))

		// Enum definitions follow the exact same qualification rules.
		enumTok := &tokens.Token{Literal: "Status"}
		enumSym := &Symbol{Token: enumTok, Value: "Status"}
		enumA := &EnumDef{
			Token:     enumTok,
			Name:      enumSym,
			PackageID: "github.com/org/a",
			ModuleKey: "pkg:github.com/org/a@local",
		}
		enumA.ZeroType = &EnumType{Token: enumTok, Def: enumA}
		enumB := &EnumDef{
			Token:     enumTok,
			Name:      enumSym,
			PackageID: "github.com/org/b",
			ModuleKey: "pkg:github.com/org/b@local",
		}
		enumB.ZeroType = &EnumType{Token: enumTok, Def: enumB}

		assert.Equal(t, "Enum:pkg:github.com/org/a@local::Status", TypeKey(enumA.ZeroType))
		assert.Equal(t, "Enum:pkg:github.com/org/b@local::Status", TypeKey(enumB.ZeroType))
		etA, eExactA := ExactTagForType(enumA.ZeroType)
		rtEA, rtEExactA := RuntimeTypeTag(&EnumValue{Def: enumA, Variant: "Ready"})
		assert.True(t, eExactA && rtEExactA)
		assert.Equal(t, etA, rtEA)
	})

	t.Run("protocols from distinct modules have distinct identity, TypeKey, and TypeConstraint.Key", func(t *testing.T) {
		tok := &tokens.Token{Literal: "Tag"}
		name := &Symbol{Token: tok, Value: "Tag"}
		tp := &Symbol{Token: tok, Value: "a"}

		pA := &Protocol{
			Token:      tok,
			Name:       name,
			PackageID:  "github.com/org/a",
			ModuleKey:  "pkg:github.com/org/a@local",
			TypeParams: []*Symbol{tp},
		}
		pB := &Protocol{
			Token:      tok,
			Name:       name,
			PackageID:  "github.com/org/b",
			ModuleKey:  "pkg:github.com/org/b@local",
			TypeParams: []*Symbol{tp},
		}

		pAClone := pA.Clone()
		assert.Equal(t, pA.PackageID, pAClone.PackageID)
		assert.Equal(t, pA.ModuleKey, pAClone.ModuleKey)
		assert.True(t, pA.SameIdentity(pAClone))
		assert.False(t, pA.SameIdentity(pB))
		assert.False(t, IsAssignableTo(pB, pA))
		assert.True(t, IsAssignableTo(pAClone, pA))

		assert.Equal(t, "Protocol:pkg:github.com/org/a@local::Tag", TypeKey(pA))
		assert.Equal(t, "Protocol:pkg:github.com/org/b@local::Tag", TypeKey(pB))

		csA := &TypeConstraint{ProtocolName: "Tag", Protocol: pA, Args: []TypeAsserter{AIntType}}
		csB := &TypeConstraint{ProtocolName: "Tag", Protocol: pB, Args: []TypeAsserter{AIntType}}
		assert.NotEqual(t, csA.Key(), csB.Key())
	})
}
