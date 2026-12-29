import { useEffect, useRef, useState } from 'react'
import '../App.css'
import { useTheme } from '../app/theme'
import { pathForRoute, type SiteRoute } from '../app/router'
import { Icon } from '../components/Icon'
import { AppointmentSection } from '../features/appointments/AppointmentSection'
import heroTeaCompanionship from '../assets/hero-tea-companionship.jpg'
import care22Image from '../assets/care-22.jpg'
import designerNew66 from '../assets/designer-new66.jpg'
import seniorCompanionship from '../assets/senior-companionship.jpg'
import seniorCaregiver from '../assets/senior-caregiver.jpg'
import carerBenefits from '../assets/carer-benefits.jpg'
import personalCareHome from '../assets/personal-care-home.jpg'
import medicationSupportHome from '../assets/medication-support-home.jpg'
import dementiaCareSupport from '../assets/dementia-care-support.jpg'
import hospitalDischargeCare from '../assets/hospital-discharge-care.jpg'
import liveInCareSupport from '../assets/live-in-care-support.jpg'

const heroSlides = [
  {
    image: heroTeaCompanionship,
    eyebrow: 'THOUGHTFUL HOME CARE, WITH HEART',
  },
  {
    image: designerNew66,
    eyebrow: 'A FRIENDLY FACE, RIGHT WHEN IT MATTERS',
  },
  {
    image: care22Image,
    eyebrow: 'CARE THAT STARTS BY LISTENING',
  },
]

const homecareServiceCards = [
  {
    id: 'homecare-personal-care',
    category: 'Core Service',
    title: 'Personal Care',
    image: personalCareHome,
    alt: 'A caregiver supporting an older woman using crutches at home',
    description: 'Respectful support with everyday personal routines, delivered in a way that preserves dignity, choice, and independence.',
    features: ['Washing and dressing support', 'Personal grooming and hygiene', 'Dignified continence care'],
    enquiry: 'Enquire About Personal Care',
  },
  {
    id: 'homecare-medication-support',
    category: 'Clinical Safety',
    title: 'Medication Support',
    image: medicationSupportHome,
    alt: 'Hands arranging medication in a pill organiser',
    description: 'Carefully planned medication support, with trained staff following agreed care plans and clinical guidance.',
    features: ['Medication reminders and administration where appropriate', 'Support for prescribed injections such as insulin', 'Administration logging and care-plan monitoring'],
    enquiry: 'Enquire About Medication Care',
  },
  {
    id: 'homecare-clinical-care',
    category: 'Specialist Support',
    title: 'Clinical Care',
    image: seniorCompanionship,
    alt: 'An older woman receiving supportive care at home',
    description: 'Care for more complex health needs, delivered by trained staff and supported through clear clinical plans.',
    features: ['PEG tube feeding and prescribed clinical treatments', 'Catheter and continence care', 'Tracheostomy care and monitoring'],
    enquiry: 'Enquire About Clinical Care',
  },
  {
    id: 'homecare-wound-care',
    category: 'Clinical Safety',
    title: 'Wound Care & Dressings',
    image: dementiaCareSupport,
    alt: 'A caregiver sharing a conversation with an older woman at home',
    description: 'Careful support for wounds and dressings, following healthcare professional guidance and the agreed care plan.',
    features: ['Leg and pressure ulcer support', 'Surgical wound care and dressing changes', 'Monitoring for changes and escalation where needed'],
    enquiry: 'Enquire About Wound Care',
  },
  {
    id: 'homecare-long-term-dementia',
    category: 'Specialist Care',
    title: 'Long-Term Condition & Dementia Care',
    image: hospitalDischargeCare,
    alt: 'Two nurses speaking with an older woman in a care-facility corridor',
    description: 'Consistent, person-centred support for long-term conditions and dementia, helping people remain comfortable and safe at home.',
    features: ['Structured routines and reassurance', 'Support for changing daily needs', 'Family involvement and calm, familiar care'],
    enquiry: 'Enquire About Specialist Care',
  },
  {
    id: 'homecare-end-of-life',
    category: 'Palliative Support',
    title: 'End-of-Life & Palliative Care',
    image: liveInCareSupport,
    alt: 'A caregiver bringing groceries to an older woman at home',
    description: 'Compassionate end-of-life support focused on comfort, dignity, familiar surroundings, and family needs.',
    features: ['Comfort-focused personal care', 'Palliative support in line with clinical plans', 'Support and reassurance for families'],
    enquiry: 'Enquire About Palliative Care',
  },
]

function PublicSite({ route }: { route: SiteRoute }) {
  const { theme, toggleTheme } = useTheme()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [selectedJob, setSelectedJob] = useState<string | null>(null)
  const applicationDialogRef = useRef<HTMLDialogElement>(null)
  const [activeHeroSlide, setActiveHeroSlide] = useState(0)
  const [heroAutoPlay, setHeroAutoPlay] = useState(true)
  const path = route === 'appointment' ? '/' : pathForRoute(route)
  const isHomePage = route === 'home' || route === 'appointment'
  useEffect(() => {
    if (route !== 'appointment') return
    window.history.replaceState(null, '', '/#appointment-form')
    window.requestAnimationFrame(() => document.getElementById('appointment-form')?.scrollIntoView())
  }, [route])
  useEffect(() => {
    const dialog = applicationDialogRef.current
    if (selectedJob && dialog && !dialog.open) dialog.showModal()
    if (!selectedJob && dialog?.open) dialog.close()
  }, [selectedJob])
  useEffect(() => {
    if (!selectedJob) return
    const handleEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setSelectedJob(null)
    }
    window.addEventListener('keydown', handleEscape)
    return () => window.removeEventListener('keydown', handleEscape)
  }, [selectedJob])
  useEffect(() => {
    if (!heroAutoPlay || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      return
    }

    const intervalId = window.setInterval(() => {
      setActiveHeroSlide((currentSlide) => (currentSlide + 1) % heroSlides.length)
    }, 5500)

    return () => window.clearInterval(intervalId)
  }, [heroAutoPlay])

  return (
    <div className="site-shell">
      <div className="site-header-stack">
        <div className="topbar">
          <div className="container topbar-inner">
            <span className="topbar-location"><Icon name="heart" size={15} /> Leicester &amp; Surrounding Leicestershire Areas</span>
            <div className="topbar-contacts">
              <Icon name="phone" size={14} />
              <span>Call us</span>
              <span>Landline:</span>
              <a href="tel:+441163320095">0116 332 0095</a>
              <span aria-hidden="true">/</span>
              <span>Mobile:</span>
              <a href="tel:+447871416690">07871 416690</a>
            </div>
          </div>
        </div>
        <header className="site-header">
          <div className="container header-inner">
            <a className="brand" href="/" aria-label="Citadel Homecare home">
              <img className="brand-mark" src="/logo.png" alt="" />
              <span className="brand-name">CITADEL HOMECARE UK LTD<small>Warm, Dependable Care</small></span>
            </a>
            <button className="mobile-menu-toggle" aria-label={mobileOpen ? 'Close menu' : 'Open menu'} aria-expanded={mobileOpen} onClick={() => setMobileOpen(!mobileOpen)}>
              <Icon name={mobileOpen ? 'x' : 'menu'} size={23} />
            </button>
            <nav className={`main-nav ${mobileOpen ? 'is-open' : ''}`} aria-label="Main navigation">
              <a className={path === '/' ? 'active' : ''} href="/">Home</a>
              <a className={path === '/about' ? 'active' : ''} href="/about">About Us</a>
              <a className={path === '/services' ? 'active' : ''} href="/services">Services</a>
              <a className={path === '/careers' ? 'active' : ''} href="/careers">Careers</a>
              <a className={path === '/contact' ? 'active' : ''} href="/contact">Contact Us</a>
            </nav>
            <div className="header-actions">
              <button className="theme-toggle" onClick={toggleTheme} aria-label={`Switch to ${theme === 'light' ? 'dark' : 'light'} mode`} title={`Switch to ${theme === 'light' ? 'dark' : 'light'} mode`}><Icon name={theme === 'light' ? 'moon' : 'sun'} size={19} /></button>
            </div>
          </div>
        </header>
      </div>

      {isHomePage ? (
        <>
          <section className="hero-section">
            <div className="hero-stage">
              <div className="hero-slides" aria-hidden="true">
                {heroSlides.map((slide, index) => (
                  <div
                    className={`hero-slide ${index === activeHeroSlide ? 'is-active' : ''}`}
                    key={slide.eyebrow}
                  >
                    <img src={slide.image} alt="" decoding="async" fetchPriority={index === activeHeroSlide ? 'high' : 'low'} />
                  </div>
                ))}
              </div>
              <div className="hero-center-message">
                <span className="hero-tag"><span /> NHS Leadership Experience • LEICESTER, UK</span>
                <h1>
                  Premium, compassionate support
                  <span>for you or your loved ones—</span>
                  <em>right in the comfort of your home.</em>
                </h1>
                <div className="hero-buttons">
                  <a className="button button-primary" href="/#appointment-form" aria-label="Book an appointment">Book an appointment <Icon name="arrow" size={18} /></a>
                </div>
              </div>
              <div className="hero-carousel-controls" aria-label="Featured care stories">
                <button
                  className="hero-carousel-arrow"
                  type="button"
                  aria-label="Previous featured story"
                  onClick={() => setActiveHeroSlide((currentSlide) => (currentSlide + heroSlides.length - 1) % heroSlides.length)}
                >
                  <Icon name="arrow" size={18} />
                </button>
                <div className="hero-carousel-dots">
                  {heroSlides.map((slide, index) => (
                    <button
                      aria-label={`Show story ${index + 1}: ${slide.eyebrow}`}
                      aria-pressed={index === activeHeroSlide}
                      className={`hero-carousel-dot ${index === activeHeroSlide ? 'is-active' : ''}`}
                      key={slide.eyebrow}
                      onClick={() => setActiveHeroSlide(index)}
                      type="button"
                    />
                  ))}
                </div>
                <button
                  className="hero-carousel-arrow"
                  type="button"
                  aria-label="Next featured story"
                  onClick={() => setActiveHeroSlide((currentSlide) => (currentSlide + 1) % heroSlides.length)}
                >
                  <Icon name="arrow" size={18} />
                </button>
                <button
                  aria-label={heroAutoPlay ? 'Pause automatic stories' : 'Play automatic stories'}
                  className="hero-carousel-pause"
                  onClick={() => setHeroAutoPlay(!heroAutoPlay)}
                  type="button"
                >
                  {heroAutoPlay ? 'Pause' : 'Play'}
                </button>
              </div>
            </div>
          </section>

          <main className="home-page-shell">
            <section className="fresh-why-choose section-pad" aria-labelledby="fresh-why-choose-title">
              <div className="container">
                <div className="fresh-why-choose-panel">
                  <span className="eyebrow">WHY CHOOSE CITADEL HOMECARE UK LTD</span>
                  <h2 id="fresh-why-choose-title">Compassionate Care Built Around You</h2>
                  <p>At CITADEL HOMECARE UK LTD, we believe every person deserves premium care delivered with dignity, respect, and compassion. We provide personalised home-care services across Leicester, supporting independence, comfort, and peace of mind.</p>
                  <div className="fresh-care-principles-list fresh-why-choose-values" aria-label="Our care values">
                    <article>
                      <span>01</span>
                      <div><h3>Dignity</h3><p>Your privacy, independence, and choices are treated with care.</p></div>
                    </article>
                    <article>
                      <span>02</span>
                      <div><h3>Choice</h3><p>Support is shaped around your routines and what matters to you.</p></div>
                    </article>
                    <article>
                      <span>03</span>
                      <div><h3>Comfort</h3><p>Care should feel reassuring, familiar, and right for you.</p></div>
                    </article>
                  </div>
                </div>
              </div>
            </section>

            <section className="fresh-promise-section section-pad" aria-labelledby="fresh-promise-title">
              <div className="container">
                <div className="fresh-highlight-inner fresh-founders-promise">
                  <img className="fresh-founders-promise-image" src={seniorCaregiver} alt="A caregiver smiling beside an older woman" loading="lazy" decoding="async" />
                  <div className="fresh-promise-content">
                    <div className="fresh-highlight-copy">
                      <span className="eyebrow">OUR PROMISE</span>
                      <h2 id="fresh-promise-title">Warm, dependable care that makes everyday life easier.</h2>
                      <p>Kind, steady support shaped around life at home.</p>
                    </div>
                    <div className="fresh-promise-list" aria-labelledby="fresh-promise-title">
                      <article className="fresh-promise-item">
                        <span className="fresh-promise-icon"><Icon name="shield" size={22} /></span>
                        <div><h3>Trained, DBS-checked carers</h3><p>Skilled, screened support you can trust.</p></div>
                        <span className="fresh-promise-number">01</span>
                      </article>
                      <article className="fresh-promise-item">
                        <span className="fresh-promise-icon"><Icon name="care" size={22} /></span>
                        <div><h3>Care shaped around you</h3><p>Plans built around your routines and needs.</p></div>
                        <span className="fresh-promise-number">02</span>
                      </article>
                      <article className="fresh-promise-item">
                        <span className="fresh-promise-icon"><Icon name="clock" size={22} /></span>
                        <div><h3>24/7 on-call support</h3><p>Our team is here when you need us.</p></div>
                        <span className="fresh-promise-number">03</span>
                      </article>
                      <article className="fresh-promise-item">
                        <span className="fresh-promise-icon"><Icon name="pound" size={22} /></span>
                        <div><h3>Clear, upfront pricing</h3><p>Know the costs before care begins.</p></div>
                        <span className="fresh-promise-number">04</span>
                      </article>
                      <article className="fresh-promise-item">
                        <span className="fresh-promise-icon"><Icon name="shield" size={22} /></span>
                        <div><h3>CQC-registered provider</h3><p>Care guided by CQC standards.</p></div>
                        <span className="fresh-promise-number">05</span>
                      </article>
                      <article className="fresh-promise-item">
                        <span className="fresh-promise-icon"><Icon name="users" size={22} /></span>
                        <div><h3>Family included</h3><p>Open updates and planning with loved ones.</p></div>
                        <span className="fresh-promise-number">06</span>
                      </article>
                    </div>
                  </div>
                </div>
              </div>
            </section>

            <section className="fresh-founders section-pad">
              <div className="container fresh-founders-inner">
                <aside className="fresh-founders-faq" aria-labelledby="fresh-founders-faq-title">
                  <div className="fresh-founders-faq-heading">
                    <span className="eyebrow">A FRIENDLY FIRST STEP</span>
                    <h2 id="fresh-founders-faq-title">Your <span>questions</span>, answered.</h2>
                    <p>A few helpful answers to make getting started feel easier.</p>
                  </div>
                  <div className="fresh-faq-list">
                    <article className="fresh-faq-item">
                      <div className="fresh-faq-question-row">
                        <div className="fresh-faq-meta"><span className="fresh-faq-number">01</span><span className="fresh-faq-icon"><Icon name="care" size={19} /></span></div>
                        <h3 className="fresh-faq-question">What kind of care can you help with?</h3>
                      </div>
                      <div className="fresh-faq-answer"><p>We provide personal care, nursing care, companionship, and support with recovery at home. We’ll take time to understand what would help and talk through the options with you.</p></div>
                    </article>
                    <article className="fresh-faq-item">
                      <div className="fresh-faq-question-row">
                        <div className="fresh-faq-meta"><span className="fresh-faq-number">02</span><span className="fresh-faq-icon"><Icon name="heart" size={19} /></span></div>
                        <h3 className="fresh-faq-question">What if I’m not sure what support we need?</h3>
                      </div>
                      <div className="fresh-faq-answer"><p>You don’t need to have it all figured out before getting in touch. Tell us a little about what’s happening, and we can explore a helpful next step together.</p></div>
                    </article>
                    <article className="fresh-faq-item">
                      <div className="fresh-faq-question-row">
                        <div className="fresh-faq-meta"><span className="fresh-faq-number">03</span><span className="fresh-faq-icon"><Icon name="home" size={19} /></span></div>
                        <h3 className="fresh-faq-question">Can care fit around our usual routine?</h3>
                      </div>
                      <div className="fresh-faq-answer"><p>We’ll listen to the routines and preferences that matter to you and discuss how support can be shaped around life at home.</p></div>
                    </article>
                    <article className="fresh-faq-item">
                      <div className="fresh-faq-question-row">
                        <div className="fresh-faq-meta"><span className="fresh-faq-number">04</span><span className="fresh-faq-icon"><Icon name="phone" size={19} /></span></div>
                        <h3 className="fresh-faq-question">What happens when I get in touch?</h3>
                      </div>
                      <div className="fresh-faq-answer"><p>A member of our team will listen, answer your questions, and learn what kind of help you’re looking for. There’s no pressure to make a decision during that first conversation.</p></div>
                    </article>
                  </div>
                </aside>
              </div>
            </section>

          </main>
          <dialog
            className="job-application-dialog"
            ref={applicationDialogRef}
            aria-labelledby="job-application-title"
            onClose={() => setSelectedJob(null)}
            onClick={(event) => {
              if (event.target === event.currentTarget) setSelectedJob(null)
            }}
          >
            <div className="job-application-header">
              <div>
                <span className="eyebrow">JOIN OUR TEAM</span>
                <h2 id="job-application-title">Apply for {selectedJob}</h2>
              </div>
              <button className="job-application-close" type="button" aria-label="Close application form" onClick={() => setSelectedJob(null)}>
                <Icon name="x" size={20} />
              </button>
            </div>
            <p className="job-application-notice" role="status">
              This form is a preview and won’t save or send your details or CV. To apply now, call Landline: <a href="tel:+441163320095">0116 332 0095</a> or Mobile: <a href="tel:+447871416690">07871 416690</a>.
            </p>
            <form className="job-application-form" onSubmit={(event) => event.preventDefault()}>
              <label>Full name<input name="fullName" type="text" autoComplete="name" maxLength={160} placeholder="Your full name" required autoFocus /></label>
              <label>Email address<input name="email" type="email" autoComplete="email" maxLength={254} placeholder="you@example.com" required /></label>
              <label>Phone number<input name="phone" type="tel" autoComplete="tel" maxLength={32} placeholder="Your phone number" required /></label>
              <label>Role<input type="text" value={selectedJob ?? ''} readOnly /></label>
              <label className="job-application-full-row">Relevant experience<textarea name="experience" rows={4} maxLength={1200} placeholder="Tell us briefly about your relevant experience." /></label>
              <label className="job-application-full-row">Upload your CV <span className="optional">(optional)</span><input name="cv" type="file" accept=".pdf,.doc,.docx,application/pdf,application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document" aria-describedby="job-application-cv-hint" /><small className="job-application-hint" id="job-application-cv-hint">PDF, DOC or DOCX. Your file won’t be sent or stored in this preview.</small></label>
              <button className="button button-primary job-application-submit" type="submit" disabled>Submit application</button>
            </form>
          </dialog>
          <section className="fresh-careers section-pad" aria-labelledby="fresh-careers-title" hidden>
            <div className="container">
              <div className="fresh-careers-heading">
                <span className="eyebrow">JOIN OUR TEAM</span>
                <h2 id="fresh-careers-title">Current Openings</h2>
              </div>
              <div className="fresh-careers-list">
                <article className="fresh-career-card">
                  <span className="fresh-career-number">01</span>
                  <h3>Home Healthcare Assistant</h3>
                  <div className="fresh-career-details">
                    <span><span aria-hidden="true">📍</span> Leicester</span>
                    <span><Icon name="clock" size={15} /> Full-Time / Part-Time</span>
                  </div>
                  <p>Deliver daily personal care, medication prompting, and companionship to clients in their homes. Experience preferred but comprehensive paid training is provided.</p>
                  <button className="fresh-career-apply" type="button" onClick={() => setSelectedJob('Home Healthcare Assistant')}>Apply Now <Icon name="arrow" size={16} /></button>
                </article>
                <article className="fresh-career-card">
                  <span className="fresh-career-number">02</span>
                  <h3>Senior Care Worker</h3>
                  <div className="fresh-career-details">
                    <span><span aria-hidden="true">📍</span> Leicester</span>
                    <span><Icon name="clock" size={15} /> Full-Time</span>
                  </div>
                  <p>Lead care shifts, perform care assessments, mentor junior staff, and ensure CQC compliance across Leicestershire visits.</p>
                  <button className="fresh-career-apply" type="button" onClick={() => setSelectedJob('Senior Care Worker')}>Apply Now <Icon name="arrow" size={16} /></button>
                </article>
                <article className="fresh-career-card">
                  <span className="fresh-career-number">03</span>
                  <h3>Night Support Worker</h3>
                  <div className="fresh-career-details">
                    <span><span aria-hidden="true">📍</span> Leicester</span>
                    <span><Icon name="clock" size={15} /> Waking / Sleeping Night</span>
                  </div>
                  <p>Provide essential overnight reassurance, medication support, and safety checks for clients requiring night-time assistance.</p>
                  <button className="fresh-career-apply" type="button" onClick={() => setSelectedJob('Night Support Worker')}>Apply Now <Icon name="arrow" size={16} /></button>
                </article>
              </div>
            </div>
          </section>
          <section className="family-feedback-section section-pad" aria-labelledby="family-feedback-title">
            <div className="container">
              <div className="family-feedback-heading">
                <span className="eyebrow">CLIENT &amp; FAMILY FEEDBACK</span>
                <h2 id="family-feedback-title">What Families in Leicester Say</h2>
              </div>
              <div className="family-feedback-list">
                <figure className="family-feedback-item">
                  <div className="family-feedback-rating" role="img" aria-label="5 out of 5 stars">★★★★★</div>
                  <blockquote><p>“Finding Citadel Homecare was an absolute blessing for our family. The carers treat my mother with such warmth, patience, and dignity. Emmanuel and Enwonoabasi’s NHS background gives us total confidence.”</p></blockquote>
                  <figcaption>
                    <span className="family-feedback-initial" aria-hidden="true">M</span>
                    <span><strong>Margaret S.</strong><small>Leicester Resident (Daughter of Client)</small></span>
                  </figcaption>
                </figure>
                <figure className="family-feedback-item">
                  <div className="family-feedback-rating" role="img" aria-label="5 out of 5 stars">★★★★★</div>
                  <blockquote><p>“After my father was discharged from hospital, Citadel stepped in immediately. Their medication support and companionship made his recovery smooth and stress-free. Truly professional!”</p></blockquote>
                  <figcaption>
                    <span className="family-feedback-initial" aria-hidden="true">D</span>
                    <span><strong>David K.</strong><small>Oadby, Leicestershire</small></span>
                  </figcaption>
                </figure>
                <figure className="family-feedback-item">
                  <div className="family-feedback-rating" role="img" aria-label="5 out of 5 stars">★★★★★</div>
                  <blockquote><p>“The carers are always punctual, polite, and attentive. They listen carefully to what dad wants each day. Transparent pricing and exceptional 24/7 support.”</p></blockquote>
                  <figcaption>
                    <span className="family-feedback-initial" aria-hidden="true">R</span>
                    <span><strong>Rachel &amp; Peter T.</strong><small>Syston, Leicester</small></span>
                  </figcaption>
                </figure>
              </div>
            </div>
          </section>
          <AppointmentSection />
        </>
      ) : <InfoPage path={path} />}

      <footer className="site-footer">
        <div className="container footer-main">
          <div className="footer-brand-col">
            <a className="brand brand-footer" href="/">
              <img className="brand-mark" src="/logo.png" alt="" />
              <span className="footer-brand-name"><strong>CITADEL HOMECARE</strong><small>CITADEL HOMECARE UK LTD</small></span>
            </a>
            <p>Delivering premium home-care services across Leicester, supporting independence, comfort, and peace of mind.</p>
            <div className="footer-phones"><Icon name="phone" size={16} /><a className="footer-phone" href="tel:+441163320095">0116 332 0095</a><span aria-hidden="true">/</span><a className="footer-phone" href="tel:+447871416690">07871 416690</a></div>
            <div className="footer-email"><Icon name="mail" size={16} /><a href="mailto:info@citadelhomecare.co.uk">info@citadelhomecare.co.uk</a></div>
          </div>
          <nav className="footer-column" aria-label="Quick links">
            <strong>Quick Links</strong>
            <a href="/">Home</a>
            <a href="/about">About Us</a>
            <a href="/services">Services</a>
            <a href="/careers">Careers</a>
            <a href="/contact">Contact Us</a>
          </nav>
          <nav className="footer-column footer-service-column" aria-label="Our services">
            <strong>Our Services</strong>
            {homecareServiceCards.map((service) => <a key={service.id} href={`/services#${service.id}`}>{service.title}</a>)}
          </nav>
        </div>
        <div className="container footer-bottom">
          <span>© {new Date().getFullYear()} CITADEL HOMECARE UK LTD. All rights reserved. Registered in England.</span>
          <span>Professionalism <i aria-hidden="true">•</i> Dignity <i aria-hidden="true">•</i> Respect</span>
        </div>
      </footer>
    </div>
  )
}

function InfoPage({ path }: { path: string }) {
  const [callDialogOpen, setCallDialogOpen] = useState(false)
  const callDialogRef = useRef<HTMLDialogElement>(null)
  const isServices = path === '/services'
  const isAbout = path === '/about'
  const isCareers = path === '/careers'
  const isContact = path === '/contact'
  useEffect(() => {
    const dialog = callDialogRef.current
    if (callDialogOpen && dialog && !dialog.open) dialog.showModal()
    if (!callDialogOpen && dialog?.open) dialog.close()
  }, [callDialogOpen])
  const title = isServices ? <>Holistic Care Services Across Leicester</> : isAbout ? <>Home care, shaped around <em>what matters.</em></> : isCareers ? <>A career with <em>purpose.</em></> : isContact ? <>We’re here to <em>listen.</em></> : <>Welcome to <em>Citadel Homecare.</em></>
  const socialChannels = [
    { label: 'WhatsApp', icon: 'whatsapp' },
    { label: 'Facebook', icon: 'facebook' },
    { label: 'LinkedIn', icon: 'linkedin' },
    { label: 'X', icon: 'twitter-x' },
  ] as const

  return (
    <main className="info-page">
      <section className="info-hero">
        <div className="container">
          <span className="eyebrow">{isServices ? 'WHAT WE DO' : isAbout ? 'OUR APPROACH' : isCareers ? 'CAREERS AT CITADEL' : 'WE’RE JUST A CALL AWAY'}</span>
          <h1>{title}</h1>
          <p>{isServices ? 'The right support can make everyday life feel a little lighter. Let’s find what works for you.' : isAbout ? 'Thoughtful, person-centred support that respects your choices and helps you feel comfortable at home.' : isCareers ? 'Build a rewarding career delivering compassionate, high-quality home care in Leicester and Leicestershire.' : 'Questions, a first step, or just not sure where to start? Talk with a real person who cares.'}</p>
          {isContact && <button className="button button-primary" type="button" onClick={() => setCallDialogOpen(true)}>Request a call <Icon name="phone" size={17} /></button>}
        </div>
      </section>
      <section className="info-content container">
        {isCareers ? (
          <div className="career-page-content">
            <section className="career-page-intro fresh-career-intro-inner">
              <div className="fresh-career-intro-copy">
                <span className="eyebrow">WORK WITH PURPOSE</span>
                <p>Build a rewarding career with CITADEL HOMECARE UK LTD, supported by experienced leadership and a team that values kindness, reliability, and high-quality care.</p>
                <div className="career-page-intro-points">
                  <span><Icon name="heart" size={16} /> Meaningful work</span>
                  <span><Icon name="users" size={16} /> A supportive team</span>
                </div>
              </div>
              <div className="fresh-career-benefits-visual" aria-labelledby="career-page-benefits-title">
                <img src={carerBenefits} alt="A carer sharing a supportive moment with an older woman outdoors" loading="lazy" decoding="async" />
                <div className="fresh-career-benefits-overlay">
                  <span className="eyebrow">YOUR BENEFITS</span>
                  <h3 id="career-page-benefits-title">Carer Benefits &amp; Support</h3>
                  <ul className="fresh-career-benefits-points">
                    <li>Competitive pay</li>
                    <li>Flexible shifts</li>
                    <li>Training &amp; CPD</li>
                    <li>Free uniform</li>
                  </ul>
                </div>
              </div>
            </section>
            <section className="contact-next-steps career-page-values" aria-labelledby="career-page-values-title">
              <div className="contact-next-heading">
                <span className="eyebrow">MORE THAN A JOB</span>
                <h2 id="career-page-values-title">Grow with a team that cares.</h2>
                <p>Bring your compassion and build your skills with support from experienced leaders.</p>
              </div>
              <div className="contact-next-grid">
                <article>
                  <span className="contact-next-number">01</span>
                  <span className="contact-next-icon"><Icon name="heart" size={20} /></span>
                  <h3>Make a difference</h3>
                  <p>Help people feel supported, respected, and more comfortable at home.</p>
                </article>
                <article>
                  <span className="contact-next-number">02</span>
                  <span className="contact-next-icon"><Icon name="care" size={20} /></span>
                  <h3>Keep learning</h3>
                  <p>Build your confidence through training and continuing professional development.</p>
                </article>
                <article>
                  <span className="contact-next-number">03</span>
                  <span className="contact-next-icon"><Icon name="users" size={20} /></span>
                  <h3>Experienced leadership</h3>
                  <p>Be supported by a team with experienced NHS leadership.</p>
                </article>
              </div>
            </section>
            <section className="career-page-contact" aria-labelledby="career-page-contact-title">
              <div>
                <span className="eyebrow">READY TO TAKE THE NEXT STEP?</span>
                <h2 id="career-page-contact-title">Let’s talk about your future with Citadel.</h2>
                <p>Email our team to find out more about working with us.</p>
              </div>
              <a className="button button-primary" href="mailto:info@citadelhomecare.co.uk">Email us <Icon name="mail" size={17} /></a>
            </section>
          </div>
        ) : isServices ? (
          <div className="service-detail-list">
            <section className="homecare-services-heading">
              <p>We provide Complex and Personal Care services across Leicester, supporting independence, comfort, and peace of mind</p>
            </section>
            <div className="homecare-services-grid">
              {homecareServiceCards.map((service) => (
                <article className="homecare-service-card" id={service.id} key={service.title}>
                  <div className="homecare-service-image-wrap">
                    <img src={service.image} alt={service.alt} loading="lazy" decoding="async" />
                  </div>
                  <div className="homecare-service-content">
                    <span className="homecare-service-category">{service.category}</span>
                    <h3>{service.title}</h3>
                    <p>{service.description}</p>
                    <ul>
                      {service.features.map((feature) => <li key={feature}>{feature}</li>)}
                    </ul>
                    <a className="homecare-service-cta" href="/#appointment-form">{service.enquiry} <Icon name="arrow" size={16} /></a>
                  </div>
                </article>
              ))}
            </div>
            <aside className="service-guidance-card">
              <span className="service-guidance-icon"><Icon name="heart" size={22} /></span>
              <div className="service-guidance-copy">
                <span className="eyebrow">HERE TO HELP</span>
                <h2>Not sure what support is right for you?</h2>
                <p>Tell us what matters and our team can help you explore the options.</p>
              </div>
              <button className="button button-primary" type="button" onClick={() => setCallDialogOpen(true)}>Talk with us <Icon name="phone" size={16} /></button>
            </aside>
          </div>
        ) : isAbout ? (
          <div className="info-about">
            <div className="info-story">
              <div className="info-founder-copy">
                <span className="eyebrow">MEET OUR FOUNDERS</span>
                <p className="founder-role">Directors &amp; Co-Founders</p>
                <p>Emmanuel and Enwonoabasi founded CITADEL HOMECARE UK LTD with a commitment to delivering care that truly makes a difference. Our years of NHS leadership and experience ensure the service remains safe, compassionate, and compliant with all CQC standards.</p>
                <div className="founder-name-grid">
                  <article className="founder-name-card">
                    <h3>Emmanuel</h3>
                    <p>Director &amp; Co-Founder</p>
                  </article>
                  <article className="founder-name-card">
                    <h3>Enwonoabasi</h3>
                    <p>Director &amp; Co-Founder</p>
                  </article>
                </div>
              </div>
            </div>
            <div className="mission-vision-grid">
              <article className="mission-vision-card">
                <span className="mission-vision-icon"><Icon name="care" size={22} /></span>
                <span className="eyebrow">OUR MISSION</span>
                <h3>Care with dignity, at home.</h3>
                <p>To deliver quality home care that enhances quality of life and provides peace of mind for families.</p>
              </article>
              <article className="mission-vision-card mission-vision-card-vision">
                <span className="mission-vision-icon"><Icon name="home" size={22} /></span>
                <span className="eyebrow">OUR VISION</span>
                <h3>A better day, in the place you call home.</h3>
                <p>To become Leicester’s most trusted provider of premium home-care services.</p>
              </article>
            </div>
            <section className="about-values" aria-labelledby="about-values-title">
              <div className="about-values-heading">
                <span className="eyebrow">OUR VALUES</span>
                <h2 id="about-values-title">The principles behind every visit.</h2>
              </div>
              <ul className="about-values-list">
                <li className="about-value">
                  <span className="about-value-icon"><Icon name="heart" size={20} /></span>
                  <h3>Dignity</h3>
                  <p>Every person deserves respect and individual honour.</p>
                </li>
                <li className="about-value">
                  <span className="about-value-icon"><Icon name="care" size={20} /></span>
                  <h3>Compassion</h3>
                  <p>Care delivered with genuine heart and empathy.</p>
                </li>
                <li className="about-value">
                  <span className="about-value-icon"><Icon name="sun" size={20} /></span>
                  <h3>Excellence</h3>
                  <p>High standards in everything we do every single day.</p>
                </li>
                <li className="about-value">
                  <span className="about-value-icon"><Icon name="shield" size={20} /></span>
                  <h3>Integrity</h3>
                  <p>Honest, transparent, and completely reliable care.</p>
                </li>
                <li className="about-value">
                  <span className="about-value-icon"><Icon name="users" size={20} /></span>
                  <h3>Community</h3>
                  <p>Supporting and empowering families across Leicester.</p>
                </li>
              </ul>
            </section>
          </div>
        ) : (
          <div className="contact-page-content">
            <section className="contact-social-section" aria-labelledby="contact-social-title">
              <div className="contact-social-copy">
                <span className="eyebrow">MORE WAYS TO CONNECT</span>
                <h2 id="contact-social-title">A familiar face, and more ways to reach us.</h2>
                <p>We’re building more ways to stay in touch. Our social channels will be available here soon; you can call or request a call back in the meantime.</p>
                <div className="contact-social-channels" aria-label="Social channels coming soon">
                  {socialChannels.map((channel) => (
                    <div className="contact-social-channel" key={channel.label} aria-label={`${channel.label}, coming soon`}>
                      <span className="contact-social-icon"><Icon name={channel.icon} size={19} /></span>
                      <span>{channel.label}</span>
                      <small>Coming soon</small>
                    </div>
                  ))}
                </div>
              </div>
            </section>
            <section className="contact-next-steps" aria-labelledby="contact-next-steps-title">
              <div className="contact-next-heading">
                <span className="eyebrow">A SIMPLE FIRST STEP</span>
                <h2 id="contact-next-steps-title">What happens next?</h2>
                <p>We’ll help you explore care at a pace that feels comfortable.</p>
              </div>
              <div className="contact-next-grid">
                <article>
                  <span className="contact-next-number">01</span>
                  <span className="contact-next-icon"><Icon name="phone" size={20} /></span>
                  <h3>Reach out</h3>
                  <p>Call us or request a call back when it suits you.</p>
                </article>
                <article>
                  <span className="contact-next-number">02</span>
                  <span className="contact-next-icon"><Icon name="heart" size={20} /></span>
                  <h3>Talk through your needs</h3>
                  <p>Tell us what matters and where a little support could help.</p>
                </article>
                <article>
                  <span className="contact-next-number">03</span>
                  <span className="contact-next-icon"><Icon name="home" size={20} /></span>
                  <h3>Explore a next step</h3>
                  <p>We’ll discuss suitable options together, with no pressure.</p>
                </article>
              </div>
            </section>
          </div>
        )}
        <dialog
          className="call-options-dialog"
          ref={callDialogRef}
          aria-labelledby="call-options-title"
          onClose={() => setCallDialogOpen(false)}
          onClick={(event) => {
            if (event.target === event.currentTarget) setCallDialogOpen(false)
          }}
        >
          <div className="call-options-header">
            <div className="call-options-heading">
              <span className="call-options-icon"><Icon name="phone" size={23} /></span>
              <div>
                <span className="eyebrow">WE’RE HERE TO HELP</span>
                <h2 id="call-options-title">Call our friendly team</h2>
                <p>Choose a number to get in touch.</p>
              </div>
            </div>
            <button className="call-options-close" type="button" aria-label="Close call options" onClick={() => setCallDialogOpen(false)}>
              <Icon name="x" size={20} />
            </button>
          </div>
          <div className="call-options-list">
            <a className="call-option" href="tel:+441163320095">
              <span className="call-option-icon"><Icon name="phone" size={19} /></span>
              <span><small>Landline</small><strong>0116 332 0095</strong></span>
              <Icon name="arrow" size={18} />
            </a>
            <a className="call-option" href="tel:+447871416690">
              <span className="call-option-icon"><Icon name="phone" size={19} /></span>
              <span><small>Mobile</small><strong>07871 416690</strong></span>
              <Icon name="arrow" size={18} />
            </a>
          </div>
          <p className="call-options-note">Tap a number to call from your device.</p>
        </dialog>
      </section>
    </main>
  )
}

export default PublicSite
