import { getCountries, getCountryCallingCode, parsePhoneNumberFromString } from 'libphonenumber-js'
import { useState, type FormEvent } from 'react'
import { Icon } from '../../components/Icon'

const regionNames = new Intl.DisplayNames(['en'], { type: 'region' })
const phoneCountries = getCountries()
  .map((code) => ({
    code,
    name: regionNames.of(code) ?? code,
    callingCode: getCountryCallingCode(code),
    flag: String.fromCodePoint(...[...code].map((letter) => letter.charCodeAt(0) + 127397)),
  }))
  .sort((a, b) => a.code === 'GB' ? -1 : b.code === 'GB' ? 1 : a.name.localeCompare(b.name))
const isValidName = (name: string) => /^[\p{L}\p{M}]+(?:[ '\u2019.-][\p{L}\p{M}]+)*$/u.test(name.trim())
const getNameError = (name: string, label: string) => isValidName(name)
  ? ''
  : `Enter a valid ${label} using letters, spaces, apostrophes, hyphens, or periods.`

export function AppointmentSection() {
  const [appointmentNotice, setAppointmentNotice] = useState<'idle' | 'sending' | 'sent' | 'error'>('idle')
  const [appointmentSubmittedAt, setAppointmentSubmittedAt] = useState('')
  const [phoneError, setPhoneError] = useState('')
  const [nameErrors, setNameErrors] = useState({ firstName: '', lastName: '' })

  const submitAppointment = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = event.currentTarget
    const formData = new FormData(form)
    const firstName = String(formData.get('firstName') ?? '').trim()
    const lastName = String(formData.get('lastName') ?? '').trim()
    const nextNameErrors = {
      firstName: getNameError(firstName, 'first name'),
      lastName: getNameError(lastName, 'last name'),
    }
    setNameErrors(nextNameErrors)
    if (nextNameErrors.firstName || nextNameErrors.lastName) {
      setAppointmentNotice('idle')
      return
    }

    const country = phoneCountries.find(({ code }) => code === formData.get('country'))?.code ?? 'GB'
    const rawPhone = String(formData.get('phone') ?? '').trim()
    const parsedPhone = parsePhoneNumberFromString(rawPhone, country)

    if (!parsedPhone || !parsedPhone.isValid()) {
      setPhoneError('Enter a valid phone number for the selected country.')
      setAppointmentNotice('idle')
      return
    }

    setPhoneError('')
    setAppointmentNotice('sending')
    const payload = {
      firstName,
      lastName,
      phoneCountryIso2: country,
      phoneCountryCode: `+${getCountryCallingCode(country)}`,
      phoneNumber: parsedPhone.formatNational(),
      phoneE164: parsedPhone.number,
      email: String(formData.get('email') ?? ''),
      primaryService: String(formData.get('service') ?? ''),
      whoNeedsCare: String(formData.get('whoNeedsCare') ?? ''),
      preferredDate: String(formData.get('preferredDate') ?? ''),
      preferredTime: String(formData.get('preferredTime') ?? ''),
      additionalNotes: String(formData.get('message') ?? ''),
    }
    try {
      const response = await fetch('/api/appointments', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      })
      if (!response.ok) throw new Error(`Call request rejected (${response.status}).`)
      const result = await response.json() as { status: string; submittedAt: string }
      if (result.status !== 'Pending' || !Number.isFinite(Date.parse(result.submittedAt))) {
        throw new Error('Appointment API returned an invalid confirmation.')
      }
      form.reset()
      setNameErrors({ firstName: '', lastName: '' })
      setAppointmentSubmittedAt(result.submittedAt)
      setAppointmentNotice('sent')
    } catch (error) {
      console.error('Call request could not be submitted.', error)
      setAppointmentNotice('error')
    }
  }

  return (
    <section className="appointment-page" id="appointment-form" aria-labelledby="appointment-section-title">
      <div className="container appointment-layout">
        <div className="appointment-copy">
          <span className="eyebrow">CARE AND SUPPORT AT HOME</span>
          <h2 id="appointment-section-title">Book an Appointment</h2>
          <p>Let’s find the right care and support for you or someone you love. Complete the form and our team will get in touch.</p>
          <div className="contact-promise"><span><Icon name="shield" size={19} /></span><p><strong>Your story stays yours.</strong><br />Your information is treated with care and kept private.</p></div>
          <div className="appointment-phone">
            <Icon name="phone" size={17} />
            <span>Need help now?</span>
            <a className="button button-primary" href="/contact">Let&apos;s talk <Icon name="arrow" size={16} /></a>
          </div>
        </div>
        <div className="appointment-card">
          <form className="appointment-form" onSubmit={submitAppointment}>
            <fieldset className="appointment-form-fields" aria-label="Book an appointment details">
              <div className="form-section">
                <h3 className="form-section-title">Your Contact Details</h3>
                <div className="form-row"><div className="field-group"><label><span className="label-text"><Icon name="users" size={15} />First Name <span aria-hidden="true">*</span></span><input name="firstName" autoComplete="given-name" maxLength={100} placeholder="Enter first name" aria-invalid={Boolean(nameErrors.firstName)} aria-describedby={nameErrors.firstName ? 'first-name-error' : undefined} onChange={() => setNameErrors((current) => ({ ...current, firstName: '' }))} onBlur={(event) => { const value = event.currentTarget.value; const error = getNameError(value, 'first name'); setNameErrors((current) => ({ ...current, firstName: error })) }} required /></label>{nameErrors.firstName && <p className="field-error" id="first-name-error" role="alert">{nameErrors.firstName}</p>}</div><div className="field-group"><label><span className="label-text"><Icon name="users" size={15} />Last Name <span aria-hidden="true">*</span></span><input name="lastName" autoComplete="family-name" maxLength={100} placeholder="Enter last name" aria-invalid={Boolean(nameErrors.lastName)} aria-describedby={nameErrors.lastName ? 'last-name-error' : undefined} onChange={() => setNameErrors((current) => ({ ...current, lastName: '' }))} onBlur={(event) => { const value = event.currentTarget.value; const error = getNameError(value, 'last name'); setNameErrors((current) => ({ ...current, lastName: error })) }} required /></label>{nameErrors.lastName && <p className="field-error" id="last-name-error" role="alert">{nameErrors.lastName}</p>}</div></div>
                <div className="form-row"><div className="field-group phone-field"><label htmlFor="appointment-phone"><span className="label-text"><Icon name="phone" size={15} />Phone Number <span aria-hidden="true">*</span></span></label><div className="phone-input-wrap"><select className="phone-country-select" name="country" defaultValue="GB" aria-label="Phone country" onChange={() => setPhoneError('')}>{phoneCountries.map(({ code, name, callingCode, flag }) => <option key={code} value={code}>{flag} {name} +{callingCode}</option>)}</select><input id="appointment-phone" name="phone" type="tel" autoComplete="tel" maxLength={32} placeholder="e.g. 07123 456789" aria-invalid={Boolean(phoneError)} aria-describedby={phoneError ? 'appointment-phone-error' : undefined} onChange={() => setPhoneError('')} required /></div>{phoneError && <p className="phone-error" id="appointment-phone-error" role="alert">{phoneError}</p>}</div><label className="email-field"><span className="label-text"><Icon name="mail" size={15} />Email Address <span aria-hidden="true">*</span></span><input name="email" type="email" autoComplete="email" maxLength={254} placeholder="you@example.com" required /></label></div>
              </div>
              <div className="form-section">
                <h3 className="form-section-title">Care Requirements</h3>
                <div className="form-row">
                  <label><span className="label-text"><Icon name="users" size={15} />Who Needs Care? <span aria-hidden="true">*</span></span><select name="whoNeedsCare" defaultValue="" required><option value="" disabled>Select who needs care</option><option>Myself</option><option>A family member</option><option>A friend or loved one</option><option>Someone else</option></select></label>
                  <label><span className="label-text"><Icon name="care" size={15} />Primary Service Required <span aria-hidden="true">*</span></span><select name="service" defaultValue="" required><option value="" disabled>Choose a care service</option><option>Personal Care</option><option>Medication Support</option><option>Clinical Care</option><option>Wound Care &amp; Dressings</option><option>Long-Term Condition &amp; Dementia Care</option><option>End-of-Life &amp; Palliative Care</option><option>Not sure yet</option></select></label>
                </div>
              </div>
              <div className="form-section">
                <h3 className="form-section-title">Appointment Preferences</h3>
                <div className="form-row"><label><span className="label-text"><Icon name="calendar" size={15} />Preferred Date</span><input name="preferredDate" type="date" aria-label="Preferred date" placeholder="dd/mm/yyyy" /></label><label><span className="label-text"><Icon name="clock" size={15} />Preferred Time</span><select name="preferredTime" defaultValue=""><option value="" disabled>Select a time</option><option>Morning</option><option>Afternoon</option><option>Evening</option><option>Flexible</option></select></label></div>
              </div>
              <label>Anything Else You’d Like Us to Know? <span className="optional">(Optional)</span><textarea name="message" rows={4} maxLength={500} placeholder="Tell us a little more about the support you're looking for..." /></label>
              <button className="button button-primary form-submit" type="submit" disabled={appointmentNotice === 'sending'}>{appointmentNotice === 'sending' ? 'Sending…' : 'Book an Appointment'} <Icon name="arrow" size={17} /></button>
              {appointmentNotice === 'sent' && <p className="form-submit-success" role="status">Your appointment request is Pending until our care team confirms it. Submitted <time dateTime={appointmentSubmittedAt}>{new Date(appointmentSubmittedAt).toLocaleString()}</time>.</p>}
              {appointmentNotice === 'error' && <p className="form-submit-notice" role="alert">Your request wasn’t sent. Please call Landline: <a href="tel:+441163320095">0116 332 0095</a> or Mobile: <a href="tel:+447871416690">07871 416690</a> to speak with our team.</p>}
            </fieldset>
          </form>
        </div>
      </div>
    </section>
  )
}
