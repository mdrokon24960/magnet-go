package transport

import (
	"context"

	"github.com/magnet/infra/logger"
	pb "github.com/magnet/infra/proto"
	"github.com/magnet/ticket/app"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GRPCServer struct {
	pb.UnimplementedTicketServiceServer
	ticketApp *app.TicketApp
}

func NewGRPCServer(app *app.TicketApp) *GRPCServer {
	return &GRPCServer{ticketApp: app}
}

func (s *GRPCServer) UpdateTicketClassification(ctx context.Context, req *pb.ClassificationRequest) (*pb.ClassificationResponse, error) {
	log := logger.New("ticket-grpc")
	err := s.ticketApp.UpdateClassification(ctx, req.TicketId, req.Category, req.Priority, float64(req.Confidence), req.Tags, req.Summary, req.ModelSlug)
	if err != nil {
		log.Error().Err(err).Msg("failed to update classification")
		return nil, status.Error(codes.Internal, "failed to update ticket")
	}
	return &pb.ClassificationResponse{Success: true}, nil
}

func (s *GRPCServer) GetDashboardStats(ctx context.Context, req *pb.DashboardStatsRequest) (*pb.DashboardStatsResponse, error) {
	stats, err := s.ticketApp.GetStats(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get ticket stats")
	}
	return &pb.DashboardStatsResponse{
		TotalTickets: int64(stats.TotalTickets),
		OpenTickets:  int64(stats.OpenTickets),
		NewTickets:   int64(stats.NewTickets),
	}, nil
}

func (s *GRPCServer) ListTickets(ctx context.Context, req *pb.ListTicketsRequest) (*pb.ListTicketsResponse, error) {
	tickets, total, err := s.ticketApp.ListTickets(ctx, int(req.Page), int(req.PageSize), req.Status, "")
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list tickets")
	}

	pbTickets := make([]*pb.TicketResponse, len(tickets))
	for i, t := range tickets {
		tr := &pb.TicketResponse{
			TicketId:    t.ID,
			CustomerId:  t.CustomerID,
			Title:       t.Title,
			Description: t.Description,
			Status:      string(t.Status),
		}
		if t.Category != nil { tr.Category = *t.Category }
		if t.Priority != nil { tr.Priority = string(*t.Priority) }
		if t.Summary != nil { tr.Summary = *t.Summary }
		pbTickets[i] = tr
	}
	return &pb.ListTicketsResponse{Tickets: pbTickets, Total: int32(total)}, nil
}

func (s *GRPCServer) CreateTicket(ctx context.Context, req *pb.CreateTicketRequest) (*pb.TicketResponse, error) {
	t, err := s.ticketApp.CreateTicket(ctx, req.CustomerId, req.Title, req.Description, "", "")
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create ticket")
	}
	return &pb.TicketResponse{
		TicketId:    t.ID,
		CustomerId:  t.CustomerID,
		Title:       t.Title,
		Description: t.Description,
		Status:      string(t.Status),
	}, nil
}

func (s *GRPCServer) UpdateTicketStatus(ctx context.Context, req *pb.UpdateStatusRequest) (*pb.TicketResponse, error) {
	err := s.ticketApp.UpdateStatus(ctx, req.TicketId, req.Status, req.AdminPrompt)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to update ticket status")
	}
	return &pb.TicketResponse{TicketId: req.TicketId, Status: req.Status}, nil
}

func (s *GRPCServer) GetTicketByID(ctx context.Context, req *pb.GetTicketRequest) (*pb.TicketResponse, error) {
	t, err := s.ticketApp.GetTicket(ctx, req.TicketId)
	if err != nil {
		return nil, status.Error(codes.NotFound, "ticket not found")
	}
	resp := &pb.TicketResponse{
		TicketId:    t.ID,
		CustomerId:  t.CustomerID,
		Title:       t.Title,
		Description: t.Description,
		Status:      string(t.Status),
	}
	if t.Category != nil { resp.Category = *t.Category }
	if t.Priority != nil { resp.Priority = string(*t.Priority) }
	if t.Summary  != nil { resp.Summary  = *t.Summary }
	return resp, nil
}

func (s *GRPCServer) UpdateTicketFeedback(ctx context.Context, req *pb.FeedbackRequest) (*pb.FeedbackResponse, error) {
	err := s.ticketApp.UpdateFeedback(ctx, req.TicketId, req.Feedback)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to update feedback")
	}
	return &pb.FeedbackResponse{Success: true}, nil
}
