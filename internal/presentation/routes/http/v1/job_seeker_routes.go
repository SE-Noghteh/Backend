package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
	"zedlancer/backend/wire"
)

func SetUpJobSeekerRoutes(v1 *gin.RouterGroup, app *wire.Application) {
	controllers := app.Controllers.GeneralControllers
	jobSeekers := v1.Group("/job-seekers")
	controller := controllers.JobSeekerController
	jobSeekers.GET("/signup-options", controller.Options)
	jobSeekers.POST("/otp", controller.RequestOTP)
	jobSeekers.POST("/signup", controller.Signup)
	setUpSignupReviewRoutes(jobSeekers, controllers.SignupReviewController, enums.RoleJobSeeker, controllers.SignupReviewController.ResubmitJobSeeker())
	jobSeekers.POST("/verify-otp", controller.VerifyOTP)

	authController := controllers.JobSeekerAuthController
	jobSeekers.POST("/login", authController.Login)
	jobSeekers.POST("/logout", authController.Logout)

	auth := middleware.NewJobSeekerAuth(app.JobSeekerAuthService)
	passport := jobSeekers.Group("/me/skill-passport", auth.Require)
	skillPassport := controllers.SkillPassportController
	passport.GET("/about-me", skillPassport.AboutMe)
	passport.PUT("/about-me", skillPassport.UpdateAboutMe)
	passport.GET("/activity", skillPassport.Activity)
	passport.GET("/skills", skillPassport.Skills)
	passport.GET("/collaborations", skillPassport.Collaborations)
	passport.GET("/employer-reviews", skillPassport.EmployerReviews)
	passport.GET("/projects", skillPassport.Projects)
	passport.GET("/projects/:id", skillPassport.ProjectPreview)
	passport.GET("/portfolio", skillPassport.Portfolio)
	passport.POST("/portfolio/personal", skillPassport.AddPersonal)
	passport.POST("/portfolio/project", skillPassport.AddProject)
	passport.PUT("/portfolio/:id", skillPassport.EditPersonal)
	passport.PATCH("/portfolio/:id/description", skillPassport.EditProject)
	passport.DELETE("/portfolio/:id", skillPassport.DeletePortfolio)

	applications := controllers.JobApplicationController
	jobSeekers.POST("/opportunities/:id/applications", auth.Require, applications.Submit)
	jobSeekers.GET("/applications", auth.Require, applications.ListMine)
	jobSeekers.GET("/applications/:id", auth.Require, applications.GetMine)
	opportunityController := controllers.JobSeekerOpportunityController
	jobSeekers.GET("/opportunities", auth.Require, opportunityController.ListJobSeekerOpportunities)
	jobSeekers.PUT("/opportunities/:id/saved", auth.Require, opportunityController.SaveOpportunity)
	jobSeekers.DELETE("/opportunities/:id/saved", auth.Require, opportunityController.UnsaveOpportunity)
	jobSeekers.GET("/me/skills", auth.Require, opportunityController.GetJobSeekerSkills)
	jobSeekers.POST("/me/skills", auth.Require, opportunityController.AddJobSeekerSkills)
	jobSeekers.PUT("/me/skills", auth.Require, opportunityController.UpdateJobSeekerSkills)
	jobSeekers.GET("/me", auth.Require, authController.Me)
	jobSeekers.GET("/documents/video", auth.Require, controller.VideoURL)
	jobSeekers.POST("/phone-change", auth.Require, controller.RequestPhoneChange)
	jobSeekers.POST("/phone-change/verify", auth.Require, controller.VerifyPhoneChange)
	jobSeekers.DELETE("/me", auth.Require, controller.DeleteAccount)

	parentApprovalController := controllers.ParentApprovalController
	jobSeekers.GET("/parent-approval/request", auth.Require, parentApprovalController.ConnectionStatus)
	jobSeekers.POST("/parent-approval/registered", auth.Require, parentApprovalController.LinkRegisteredParent)
	jobSeekers.POST("/parent-approval/invite", auth.Require, parentApprovalController.InviteParent)
	setUpPasswordResetRoutes(jobSeekers, controllers.PasswordResetController, enums.RoleJobSeeker)

	agreements := controllers.WorkAgreementController
	jobSeekers.GET("/internships", agreements.SeekerInternshipEnrollments)
	jobSeekers.GET("/internships/:id/learning", agreements.SeekerInternshipLearning)
	jobSeekers.GET("/internships/:id/learning/resources/:resourceId", agreements.SeekerInternshipResource)
	jobSeekers.PUT("/internships/:id/learning/lessons/:lessonId/read", agreements.ReadInternshipLesson)
	work := jobSeekers.Group("/work-agreements", shared.WorkAgreementRole(enums.RoleJobSeeker))
	work.GET("", agreements.SeekerWorkList)
	work.GET("/:id", agreements.SeekerWorkDetail)
	work.GET("/:id/chat/messages", agreements.SeekerWorkChatHistory)
	work.GET("/:id/chat/ws", agreements.SeekerWorkChatSocket)
	work.PUT("/:id/terms/approval", agreements.ApproveWorkTerms)
	work.PUT("/:id/delivery-plan/review", agreements.ReviewWorkPlan)
	work.PUT("/:id/final-approval", agreements.SeekerWorkFinal)

	collaborations := jobSeekers.Group("/work-collaborations", shared.WorkAgreementRole(enums.RoleJobSeeker))
	collaborations.GET("", agreements.SeekerWorkCollaborationList)
	collaborations.GET("/:id", agreements.SeekerWorkCollaborationDetail)
	collaborations.PUT("/:id/versions/:version/submissions/:attempt", agreements.SubmitWorkVersion)
	collaborations.GET("/:id/versions/:version/submissions/:attempt/attachments/:attachmentId", agreements.SeekerWorkAttachment)
	collaborations.POST("/:id/ratings", agreements.SeekerWorkRate)
	collaborations.GET("/:id/ratings", agreements.SeekerWorkRatings)

	jobSeekers.GET("/contracts", agreements.SeekerList)
	jobSeekers.GET("/collaborations", agreements.JobSeekerCollaborations)
	jobSeekers.PUT("/contracts/:id/decision", agreements.SeekerDecision)
	jobSeekers.POST("/contracts/:id/deliveries", agreements.SubmitDelivery)
	jobSeekers.PUT("/contracts/:id/cancellation", agreements.CancelBySeeker)
}
