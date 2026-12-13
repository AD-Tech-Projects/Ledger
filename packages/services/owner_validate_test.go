package services

import (
	"errors"
	"testing"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// # Main Flux
func TestValidateOwnerCases(t *testing.T) {
	tests := []struct {
		name        string
		countryCode domain.CountryCode
		ownerType   domain.OwnerType
		document    string
	}{
		{"brazilian individual with a CPF", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "529.982.247-25"},
		{"brazilian individual with a CPF ending in zero check digit", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "123.456.789-09"},
		{"brazilian individual with an alphanumeric CPF", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "12A.BC3.456-02"},
		{"brazilian individual with a lowercase alphanumeric CPF", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "12a.bc3.456-02"},
		{"brazilian company with a numeric CNPJ", domain.COUNTRY_BR, domain.OWNER_COMPANY, "11.222.333/0001-81"},
		{"brazilian company with an alphanumeric CNPJ", domain.COUNTRY_BR, domain.OWNER_COMPANY, "12.ABC.345/01DE-35"},
		{"brazilian company with a lowercase alphanumeric CNPJ", domain.COUNTRY_BR, domain.OWNER_COMPANY, "12.abc.345/01de-35"},
		{"american individual with a SSN", domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "123-45-6789"},
		{"american company with an EIN", domain.COUNTRY_US, domain.OWNER_COMPANY, "12-3456789"},
		{"european individual with any document", domain.COUNTRY_EU, domain.OWNER_INDIVIDUAL, "X1234567L"},
		{"european company with any document", domain.COUNTRY_EU, domain.OWNER_COMPANY, "DE123456789"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner := newTestOwner(test.countryCode, test.ownerType, test.document)
			identifier := owner.UniqueIdentifier

			if err := validateOwner(owner); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertOwnerIdentifierUnchanged(t, owner, identifier)
		})
	}
}

func TestResolveOwnerUniqueIdentifierCases(t *testing.T) {
	tests := []struct {
		name        string
		countryCode domain.CountryCode
		ownerType   domain.OwnerType
		value       string
		want        string
	}{
		{"formatted CPF", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "529.982.247-25", "BR:INDIVIDUAL:52998224725"},
		{"CPF without punctuation", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "52998224725", "BR:INDIVIDUAL:52998224725"},
		{"formatted CNPJ", domain.COUNTRY_BR, domain.OWNER_COMPANY, "11.222.333/0001-81", "BR:COMPANY:11222333000181"},
		{"lowercase alphanumeric CNPJ", domain.COUNTRY_BR, domain.OWNER_COMPANY, "12.abc.345/01de-35", "BR:COMPANY:12ABC34501DE35"},
		{"document with spaces around", domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "  123-45-6789\n", "US:INDIVIDUAL:123456789"},
		{"european document in lowercase", domain.COUNTRY_EU, domain.OWNER_COMPANY, "de123456789", "EU:COMPANY:DE123456789"},
		{"prebuilt identifier", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "BR:INDIVIDUAL:52998224725", "BR:INDIVIDUAL:52998224725"},
		{"prebuilt identifier with a formatted document", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "BR:INDIVIDUAL:529.982.247-25", "BR:INDIVIDUAL:52998224725"},
		{"prebuilt identifier in lowercase", domain.COUNTRY_US, domain.OWNER_COMPANY, "us:company:12-3456789", "US:COMPANY:123456789"},
		{"prebuilt identifier in mixed case", domain.COUNTRY_EU, domain.OWNER_INDIVIDUAL, "Eu:Individual:x1234567l", "EU:INDIVIDUAL:X1234567L"},
		{"resolving a resolved identifier is stable", domain.COUNTRY_BR, domain.OWNER_COMPANY, "BR:COMPANY:12ABC34501DE35", "BR:COMPANY:12ABC34501DE35"},
		{"legacy owner without country", domain.COUNTRY_UNKNOWN, domain.OWNER_INDIVIDUAL, "123.456.789-09", ":INDIVIDUAL:12345678909"},
		{"legacy prebuilt identifier without country", domain.COUNTRY_UNKNOWN, domain.OWNER_COMPANY, ":COMPANY:11.222.333/0001-81", ":COMPANY:11222333000181"},
		{"document with a non ASCII letter keeps it upper-cased", domain.COUNTRY_EU, domain.OWNER_INDIVIDUAL, "çx1", "EU:INDIVIDUAL:ÇX1"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveOwnerUniqueIdentifier(test.countryCode, test.ownerType, test.value)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != test.want {
				t.Fatalf("resolveOwnerUniqueIdentifier(%q, %q, %q) = %q, want %q", test.countryCode, test.ownerType, test.value, got, test.want)
			}
		})
	}
}

func TestBuildOwnerUniqueIdentifierCases(t *testing.T) {
	tests := []struct {
		name        string
		countryCode domain.CountryCode
		ownerType   domain.OwnerType
		document    string
		want        string
	}{
		{"formatted document", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "529.982.247-25", "BR:INDIVIDUAL:52998224725"},
		{"lowercase parts", "br", "individual", "abc", "BR:INDIVIDUAL:ABC"},
		{"empty document", domain.COUNTRY_US, domain.OWNER_COMPANY, "", "US:COMPANY:"},
		{"document with only punctuation", domain.COUNTRY_US, domain.OWNER_COMPANY, "-./ ", "US:COMPANY:"},
		{"unknown country", domain.COUNTRY_UNKNOWN, domain.OWNER_INDIVIDUAL, "123", ":INDIVIDUAL:123"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := buildOwnerUniqueIdentifier(test.countryCode, test.ownerType, test.document); got != test.want {
				t.Fatalf("buildOwnerUniqueIdentifier = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPrepareOwnerCases(t *testing.T) {
	tests := []struct {
		name  string
		owner domain.Owner
		want  domain.Owner
	}{
		{"formatted CPF", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "529.982.247-25"},
			domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "BR:INDIVIDUAL:52998224725"}},
		{"prebuilt identifier", domain.Owner{Type: domain.OWNER_COMPANY, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "br:company:11.222.333/0001-81"},
			domain.Owner{Type: domain.OWNER_COMPANY, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "BR:COMPANY:11222333000181"}},
		{"american company with its ID", domain.Owner{ID: "owner-id", Type: domain.OWNER_COMPANY, CountryCode: domain.COUNTRY_US, UniqueIdentifier: "12-3456789"},
			domain.Owner{ID: "owner-id", Type: domain.OWNER_COMPANY, CountryCode: domain.COUNTRY_US, UniqueIdentifier: "US:COMPANY:123456789"}},
		{"european individual", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_EU, UniqueIdentifier: "x 1234567 l"},
			domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_EU, UniqueIdentifier: "EU:INDIVIDUAL:X1234567L"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner := test.owner
			original := owner

			prepared, err := prepareOwner(&owner)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if prepared == &owner {
				t.Fatal("prepareOwner must return a copy")
			}
			if *prepared != test.want {
				t.Fatalf("prepared owner = %+v, want %+v", *prepared, test.want)
			}
			if owner != original {
				t.Fatalf("the received owner changed: got %+v, want %+v", owner, original)
			}
		})
	}
}

// # Failures
func TestValidateOwnerRejectsInvalidOwners(t *testing.T) {
	tests := []struct {
		name  string
		owner *domain.Owner
	}{
		{"nil owner", nil},
		{"unknown country", newTestOwner(domain.COUNTRY_UNKNOWN, domain.OWNER_INDIVIDUAL, "52998224725")},
		{"unsupported country", newTestOwner("XX", domain.OWNER_INDIVIDUAL, "52998224725")},
		{"empty owner type", newTestOwner(domain.COUNTRY_BR, "", "52998224725")},
		{"invalid owner type", newTestOwner(domain.COUNTRY_BR, "FOO", "52998224725")},
		{"lowercase owner type", newTestOwner(domain.COUNTRY_BR, "individual", "52998224725")},
		{"empty document", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "")},
		{"document with only punctuation", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "...-")},
		{"identifier without the document part", &domain.Owner{CountryCode: domain.COUNTRY_BR, Type: domain.OWNER_INDIVIDUAL, UniqueIdentifier: "BR:INDIVIDUAL"}},
		{"identifier of another country", &domain.Owner{CountryCode: domain.COUNTRY_BR, Type: domain.OWNER_INDIVIDUAL, UniqueIdentifier: "US:INDIVIDUAL:52998224725"}},
		{"identifier of another owner type", &domain.Owner{CountryCode: domain.COUNTRY_BR, Type: domain.OWNER_INDIVIDUAL, UniqueIdentifier: "BR:COMPANY:52998224725"}},
		{"CPF with a wrong first check digit", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "52998224735")},
		{"CPF with a wrong second check digit", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "52998224726")},
		{"CPF with repeated digits", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "111.111.111-11")},
		{"CPF with zeros", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "000.000.000-00")},
		{"CPF too short", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "5299822472")},
		{"CPF too long", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "529982247250")},
		{"CPF with letters in the check digits", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "5299822472A")},
		{"alphanumeric CPF with a wrong check digit", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "12ABC345603")},
		{"CPF with repeated letters", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "AAAAAAAAAAA")},
		{"CPF with a non ASCII letter", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "12ÇBC345602")},
		{"CNPJ given for an individual", newTestOwner(domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "11222333000181")},
		{"CPF given for a company", newTestOwner(domain.COUNTRY_BR, domain.OWNER_COMPANY, "52998224725")},
		{"CNPJ with a wrong first check digit", newTestOwner(domain.COUNTRY_BR, domain.OWNER_COMPANY, "11222333000191")},
		{"CNPJ with a wrong second check digit", newTestOwner(domain.COUNTRY_BR, domain.OWNER_COMPANY, "11222333000182")},
		{"CNPJ with repeated digits", newTestOwner(domain.COUNTRY_BR, domain.OWNER_COMPANY, "00000000000000")},
		{"alphanumeric CNPJ with a wrong check digit", newTestOwner(domain.COUNTRY_BR, domain.OWNER_COMPANY, "12ABC34501DE36")},
		{"CNPJ with letters in the check digits", newTestOwner(domain.COUNTRY_BR, domain.OWNER_COMPANY, "12ABC34501DE3A")},
		{"CNPJ with a non ASCII letter", newTestOwner(domain.COUNTRY_BR, domain.OWNER_COMPANY, "12ÇBC34501DE35")},
		{"SSN with area 000", newTestOwner(domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "000-45-6789")},
		{"SSN with area 666", newTestOwner(domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "666-45-6789")},
		{"SSN with area 9XX (ITIN)", newTestOwner(domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "912-45-6789")},
		{"SSN with group 00", newTestOwner(domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "123-00-6789")},
		{"SSN with serial 0000", newTestOwner(domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "123-45-0000")},
		{"SSN too short", newTestOwner(domain.COUNTRY_US, domain.OWNER_INDIVIDUAL, "12345678")},
		{"EIN with letters", newTestOwner(domain.COUNTRY_US, domain.OWNER_COMPANY, "12-345678A")},
		{"EIN with zeros", newTestOwner(domain.COUNTRY_US, domain.OWNER_COMPANY, "00-0000000")},
		{"EIN too long", newTestOwner(domain.COUNTRY_US, domain.OWNER_COMPANY, "12-34567890")},
		{"european owner without document", newTestOwner(domain.COUNTRY_EU, domain.OWNER_COMPANY, "")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			identifier := ""
			if test.owner != nil {
				identifier = test.owner.UniqueIdentifier
			}

			err := validateOwner(test.owner)
			var validationErr *ownerValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidOwner) {
				t.Fatalf("expected owner validation error, got %v", err)
			}
			if test.owner != nil {
				assertOwnerIdentifierUnchanged(t, test.owner, identifier)
			}
		})
	}
}

func TestResolveOwnerUniqueIdentifierRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		countryCode domain.CountryCode
		ownerType   domain.OwnerType
		value       string
	}{
		{"unsupported country", "XX", domain.OWNER_INDIVIDUAL, "52998224725"},
		{"lowercase country", "br", domain.OWNER_INDIVIDUAL, "52998224725"},
		{"empty owner type", domain.COUNTRY_BR, "", "52998224725"},
		{"invalid owner type", domain.COUNTRY_BR, "FOO", "52998224725"},
		{"lowercase owner type", domain.COUNTRY_BR, "individual", "52998224725"},
		{"empty document", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, ""},
		{"blank document", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, " \t\n"},
		{"document with only punctuation", domain.COUNTRY_US, domain.OWNER_COMPANY, "..-/"},
		{"prebuilt identifier without document", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "BR:INDIVIDUAL:"},
		{"prebuilt identifier with a blank document", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "BR:INDIVIDUAL: - "},
		{"prebuilt identifier of another country", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "US:INDIVIDUAL:52998224725"},
		{"prebuilt identifier of another owner type", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, "BR:COMPANY:52998224725"},
		{"prebuilt identifier of another country and type", domain.COUNTRY_US, domain.OWNER_COMPANY, "BR:INDIVIDUAL:52998224725"},
		{"prebuilt identifier without country for a known country", domain.COUNTRY_BR, domain.OWNER_INDIVIDUAL, ":INDIVIDUAL:52998224725"},
		{"prebuilt identifier with a country for the unknown country", domain.COUNTRY_UNKNOWN, domain.OWNER_INDIVIDUAL, "BR:INDIVIDUAL:52998224725"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveOwnerUniqueIdentifier(test.countryCode, test.ownerType, test.value)

			var validationErr *ownerValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidOwner) {
				t.Fatalf("expected owner validation error, got %v", err)
			}
			if got != "" {
				t.Fatalf("identifier = %q, want empty after a failure", got)
			}
		})
	}
}

func TestPrepareOwnerRejectsInvalidOwners(t *testing.T) {
	tests := []struct {
		name  string
		owner domain.Owner
	}{
		{"unknown country", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_UNKNOWN, UniqueIdentifier: "52998224725"}},
		{"unsupported country", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: "XX", UniqueIdentifier: "52998224725"}},
		{"invalid type", domain.Owner{Type: "FOO", CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "52998224725"}},
		{"empty identifier", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR}},
		{"CPF with a wrong check digit", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "529.982.247-26"}},
		{"CPF given for a company", domain.Owner{Type: domain.OWNER_COMPANY, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "529.982.247-25"}},
		{"EIN of zeros for a company", domain.Owner{Type: domain.OWNER_COMPANY, CountryCode: domain.COUNTRY_US, UniqueIdentifier: "00-0000000"}},
		{"prebuilt identifier of another country", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "US:INDIVIDUAL:123456789"}},
		{"prebuilt identifier with only two parts", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "BR:INDIVIDUAL"}},
		{"prebuilt identifier with four parts", domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: "BR:INDIVIDUAL:529:98224725"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner := test.owner
			original := owner

			prepared, err := prepareOwner(&owner)

			var validationErr *ownerValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidOwner) {
				t.Fatalf("expected owner validation error, got %v", err)
			}
			if prepared != nil {
				t.Fatalf("prepared owner = %+v, want nil after a failure", *prepared)
			}
			if owner != original {
				t.Fatalf("the received owner changed: got %+v, want %+v", owner, original)
			}
		})
	}
}

func TestValidateOwnerRejectsIdentifiersThatAreNotInTheCanonicalForm(t *testing.T) {
	tests := []struct {
		name       string
		identifier string
	}{
		{"lowercase country", "br:INDIVIDUAL:52998224725"},
		{"lowercase type", "BR:individual:52998224725"},
		{"formatted document", "BR:INDIVIDUAL:529.982.247-25"},
		{"extra part", "BR:INDIVIDUAL:52998224725:1"},
		{"only the document", "52998224725"},
		{"empty identifier", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner := &domain.Owner{Type: domain.OWNER_INDIVIDUAL, CountryCode: domain.COUNTRY_BR, UniqueIdentifier: test.identifier}

			err := validateOwner(owner)

			if !errors.Is(err, ErrInvalidOwner) {
				t.Fatalf("expected ErrInvalidOwner, got %v", err)
			}
			assertOwnerIdentifierUnchanged(t, owner, test.identifier)
		})
	}
}

func TestOwnerValidationErrorMessageAndSentinel(t *testing.T) {
	err := &ownerValidationError{message: "reason"}

	if got := err.Error(); got != "OwnerValidationError:reason" {
		t.Fatalf("Error() = %q, want %q", got, "OwnerValidationError:reason")
	}
	if !errors.Is(err, ErrInvalidOwner) || err.Unwrap() != ErrInvalidOwner {
		t.Fatalf("expected the error to wrap ErrInvalidOwner, got %v", err.Unwrap())
	}
}

// helpers
func newTestOwner(countryCode domain.CountryCode, ownerType domain.OwnerType, document string) *domain.Owner {
	return &domain.Owner{
		Type:             ownerType,
		CountryCode:      countryCode,
		UniqueIdentifier: buildOwnerUniqueIdentifier(countryCode, ownerType, document),
	}
}

func assertOwnerIdentifierUnchanged(t *testing.T, owner *domain.Owner, want string) {
	t.Helper()
	if owner.UniqueIdentifier != want {
		t.Fatalf("owner unique identifier = %q, want %q", owner.UniqueIdentifier, want)
	}
}
